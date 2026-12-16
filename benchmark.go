package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed benchmarks/sum-mid.sjk
var sumMidSJK []byte

type joyBenchLine struct {
	Iterations int     `json:"iterations"`
	NSPerOp    float64 `json:"ns_per_op"`
	StepsPerOp float64 `json:"steps_per_op"`
}

type benchReport struct {
	iterations   int
	duration     string
	Schema       int       `json:"schema"`
	GeneratedUTC string    `json:"generated_utc"`
	Platform     string    `json:"platform"`
	Machine      string    `json:"machine"`
	GoVersion    string    `json:"go_version"`
	ShenJoyRev   string    `json:"shen_joy_revision"`
	ShenGoRev    string    `json:"shen_go_revision"`
	ImageSHA     string    `json:"image_checksum"`
	Workload     string    `json:"workload"`
	Samples      int       `json:"samples"`
	ShenJoyNS    []float64 `json:"shen_joy_ns_per_op"`
	ShenGoNS     []float64 `json:"shen_go_ns_per_op"`
	ShenJoySteps float64   `json:"shen_joy_steps_per_op"`
}

func cmdBench(args []string) int {
	fs := newFlagSet("bifrost bench")
	samples := fs.Int("samples", 10, "independent samples per runtime")
	iterations := fs.Int("iterations", 500, "shen-joy VM runs per sample")
	benchtime := fs.String("benchtime", "500ms", "Go benchmark duration per sample")
	output := fs.String("output", "", "write Markdown report to this path")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	if err := fs.Parse(reorderArgs(args, "samples", "iterations", "benchtime", "output")); err != nil {
		return 2
	}
	if fs.NArg() > 0 && fs.Arg(0) != "shen-joy-vs-shen-go" {
		fmt.Fprintf(os.Stderr, "bifrost bench: unknown benchmark %q\n", fs.Arg(0))
		return 2
	}
	if *samples < 1 || *iterations < 1 {
		fmt.Fprintln(os.Stderr, "bifrost bench: samples and iterations must be positive")
		return 2
	}
	report, err := runShenJoyVsGo(*samples, *iterations, *benchtime)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost bench:", err)
		return 1
	}
	var rendered []byte
	if *jsonOut {
		rendered, _ = json.MarshalIndent(report, "", "  ")
		rendered = append(rendered, '\n')
	} else {
		rendered = []byte(renderBenchMarkdown(report))
	}
	if *output != "" {
		if err := os.WriteFile(*output, rendered, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "bifrost bench: writing report:", err)
			return 1
		}
	}
	_, _ = os.Stdout.Write(rendered)
	return 0
}

func runShenJoyVsGo(samples, iterations int, benchtime string) (benchReport, error) {
	joy, joyDir := resolveJoy()
	if joy == "" {
		return benchReport{}, fmt.Errorf("shen-joy not found (use the Bifrost Nix composer or set BIFROST_SHEN_JOY)")
	}
	goDir := os.Getenv("BIFROST_SHEN_GO_DIR")
	if goDir == "" {
		goDir = sibling("shen-go")
	}
	goDir, _ = filepath.Abs(goDir)
	if _, err := os.Stat(filepath.Join(goDir, "go.mod")); err != nil {
		return benchReport{}, fmt.Errorf("shen-go checkout not found at %s (set BIFROST_SHEN_GO_DIR)", goDir)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return benchReport{}, fmt.Errorf("Go toolchain not found; use the Bifrost Nix composer")
	}
	tmp, err := os.MkdirTemp("", "bifrost-shen-joy-bench-")
	if err != nil {
		return benchReport{}, err
	}
	defer os.RemoveAll(tmp)
	source, image := filepath.Join(tmp, "sum-mid.sjk"), filepath.Join(tmp, "sum-mid.sji")
	if err := os.WriteFile(source, sumMidSJK, 0o644); err != nil {
		return benchReport{}, err
	}
	commands := benchmarkCommands(source, image, samples, iterations, benchtime)
	if out, err := exec.Command(joy, commands[0]...).CombinedOutput(); err != nil {
		return benchReport{}, fmt.Errorf("compiling shen-joy benchmark: %v\n%s", err, out)
	}
	joySamples := make([]float64, 0, samples)
	steps := float64(0)
	for i := 0; i < samples; i++ {
		out, err := exec.Command(joy, commands[1]...).CombinedOutput()
		if err != nil {
			return benchReport{}, fmt.Errorf("shen-joy sample %d: %v\n%s", i+1, err, out)
		}
		var line joyBenchLine
		if err := json.Unmarshal(out, &line); err != nil {
			return benchReport{}, fmt.Errorf("parsing shen-joy sample: %w: %s", err, out)
		}
		if !validJoy(line, iterations) {
			return benchReport{}, fmt.Errorf("invalid shen-joy sample %d", i+1)
		}
		joySamples = append(joySamples, line.NSPerOp)
		steps = line.StepsPerOp
	}
	cmd := exec.Command("go", commands[2]...)
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return benchReport{}, fmt.Errorf("shen-go benchmark: %v\n%s", err, out)
	}
	matches := goSampleFields(string(out))
	if len(matches) != samples {
		return benchReport{}, fmt.Errorf("expected %d shen-go samples, parsed %d\n%s", samples, len(matches), out)
	}
	goSamples := make([]float64, 0, samples)
	for _, m := range matches {
		n, err := strconv.ParseFloat(m, 64)
		if err != nil || n <= 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return benchReport{}, fmt.Errorf("invalid shen-go sample %q", m)
		}
		goSamples = append(goSamples, n)
	}
	inspect, err := exec.Command(joy, commands[3]...).CombinedOutput()
	if err != nil {
		return benchReport{}, fmt.Errorf("inspecting shen-joy image: %w", err)
	}
	return benchReport{
		iterations: iterations, duration: benchtime, Schema: 1, GeneratedUTC: time.Now().UTC().Format(time.RFC3339),
		Platform: runtime.GOOS + "/" + runtime.GOARCH, Machine: machineName(),
		GoVersion: commandText("go", "version"), ShenJoyRev: gitRev(joyDir), ShenGoRev: gitRev(goDir),
		ImageSHA: fieldLine(string(inspect), "checksum:"), Workload: "sum-mid(0, 8000) = 32004000", Samples: samples,
		ShenJoyNS: joySamples, ShenGoNS: goSamples, ShenJoySteps: steps,
	}, nil
}

func resolveJoy() (string, string) {
	if p := os.Getenv("BIFROST_SHEN_JOY"); p != "" {
		a, _ := filepath.Abs(p)
		return a, sibling("shen-joy")
	}
	if p, err := exec.LookPath("shen-joy"); err == nil {
		return p, sibling("shen-joy")
	}
	d := sibling("shen-joy")
	for _, p := range []string{filepath.Join(d, "build", "shen-joy"), filepath.Join(d, "result", "bin", "shen-joy")} {
		if _, err := os.Stat(p); err == nil {
			return p, d
		}
	}
	return "", d
}

func sibling(name string) string {
	cwd, _ := os.Getwd()
	p, _ := filepath.Abs(filepath.Join(cwd, "..", name))
	return p
}

func commandText(name string, args ...string) string {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func gitRev(dir string) string {
	s := commandText("git", "-C", dir, "rev-parse", "HEAD")
	if s == "" {
		return "unknown"
	}
	status, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return "unknown"
	}
	if len(status) != 0 {
		s += "+dirty"
	}
	return s
}

func machineName() string {
	if runtime.GOOS == "darwin" {
		if s := commandText("sysctl", "-n", "machdep.cpu.brand_string"); s != "" {
			return s
		}
	}
	if s := commandText("uname", "-m"); s != "" {
		return s
	}
	return "unknown"
}

func fieldLine(text, prefix string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(l, prefix))
		}
	}
	return "unknown"
}

func shortRev(s string) string {
	dirty := strings.HasSuffix(s, "+dirty")
	s = strings.TrimSuffix(s, "+dirty")
	if len(s) > 12 {
		s = s[:12]
	}
	if dirty {
		return s + "+dirty"
	}
	return s
}

func formatSamples(xs []float64) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.FormatFloat(x, 'f', 0, 64)
	}
	return strings.Join(parts, ", ")
}
