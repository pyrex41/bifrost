package main

import (
	"bytes"

	"context"
	"github.com/pyrex41/shen-go/kl"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	timeoutDefault = 60 * time.Second
	timeoutHeavy   = 300 * time.Second
)

// pathext returns the lowercased Windows executable extensions.
func pathext() []string {
	raw := os.Getenv("PATHEXT")
	if raw == "" {
		raw = ".COM;.EXE;.BAT;.CMD"
	}
	var out []string
	for _, e := range strings.Split(raw, ";") {
		if strings.TrimSpace(e) != "" {
			out = append(out, strings.ToLower(e))
		}
	}
	return out
}

func isWindows() bool { return runtime.GOOS == "windows" }

// findExecutablePath returns an existing executable for path, or "".
// The path itself if it exists; otherwise, on Windows, path + each PATHEXT ext
// (default_paths are written POSIX-style; the real launcher is shen.exe/.cmd).
func findExecutablePath(path string) string {
	return findExecutableFor(path, isWindows(), pathext())
}

// findExecutableFor is the OS-parameterised core (tested on any OS).
func findExecutableFor(path string, windows bool, exts []string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if windows {
		for _, ext := range exts {
			cand := path + ext
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	return ""
}

// wrapExecutable makes argv[0] runnable on this platform: on Windows a .bat/.cmd
// is wrapped in `cmd /c` and a .sh in `sh` (CreateProcess can't launch them
// directly). No-op elsewhere and for native/.exe launchers.
func wrapExecutable(argv []string) []string { return wrapExecutableFor(argv, isWindows()) }

// wrapExecutableFor is the OS-parameterised core (tested on any OS).
func wrapExecutableFor(argv []string, windows bool) []string {
	if windows && len(argv) > 0 {
		low := strings.ToLower(argv[0])
		switch {
		case strings.HasSuffix(low, ".bat"), strings.HasSuffix(low, ".cmd"):
			return append([]string{"cmd", "/c"}, argv...)
		case strings.HasSuffix(low, ".sh"):
			return append([]string{"sh"}, argv...)
		}
	}
	return argv
}

func launcherArgv(cfg Adapter, argv []string) []string {
	return stringList(shenCall("bf.with-launcher", shenStrings(cfg.Launcher), shenStrings(argv)))
}

// normalize strips launcher chatter so behaviour is compared, not chrome. A
// shared output normalizer (run-time banner, (fn ...) load
// echoes, shen-lua's trailing value echo, suite-supplied prefixes, blank runs).
func normalize(text string, extraPrefixes []string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	records := kl.Nil
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimRight(lines[i], " \t")
		trimmed := strings.TrimSpace(line)
		extra := false
		for _, prefix := range extraPrefixes {
			if strings.HasPrefix(trimmed, prefix) {
				extra = true
				break
			}
		}
		records = kl.Cons(listObjects([]kl.Obj{kl.MakeString(line), kl.MakeString(trimmed),
			controllerBool(strings.HasPrefix(trimmed, "run time:")),
			controllerBool(strings.HasPrefix(trimmed, "(fn ") && strings.HasSuffix(trimmed, ")")), controllerBool(extra)}), records)
	}
	return strings.Join(stringList(shenCall("bf.normalize", records)), "\n")
}

func hasCapabilitySkip(norm string) bool {
	lines := strings.Split(norm, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return shenCall("bf.skip-line", shenStrings(lines)) == kl.True
}

// maxCapture bounds what one invocation may buffer. A port whose REPL loops
// at stdin EOF (canonical Shen, upstream shen-scheme 0.50) prints megabytes
// per second until the timeout; keeping the head is enough to report it.
const maxCapture = 8 << 20

type cappedBuffer struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := maxCapture - c.buf.Len(); room > 0 {
		if len(p) > room {
			c.buf.Write(p[:room])
			c.truncated = true
		} else {
			c.buf.Write(p)
		}
	} else if len(p) > 0 {
		c.truncated = true
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	if c.truncated {
		return c.buf.String() + "\n[bifrost: output truncated]\n"
	}
	return c.buf.String()
}

// runResult captures the portable process outcome used by the matrix.
type runResult struct {
	Rc        int // -1 if unknown/timeout
	Out       string
	Truncated bool
	Timeout   bool
}

// runInvocation runs argv, capturing combined stdout+stderr. cwd optional.
// stdinEOF feeds an immediately-closed stdin (the EOF probe); otherwise stdin
// is the null device.
func runInvocation(argv []string, timeout time.Duration, stdinEOF bool, cwd string) runResult {
	argv = wrapExecutable(argv)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	if stdinEOF {
		cmd.Stdin = strings.NewReader("")
	} // else nil -> null device
	var buf cappedBuffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return runResult{Rc: -1, Out: buf.String(), Timeout: true}
	}
	rc := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		} else {
			// launcher missing / spawn error
			return runResult{Rc: -1, Out: "launcher error: " + err.Error(), Timeout: false}
		}
	}
	return runResult{Rc: rc, Out: buf.String(), Truncated: buf.truncated}
}

// aCase is a single corpus/suite case (the JSON shape in cases/*.json and suite
// manifests). Fields are a superset across modes.
type aCase struct {
	Name            string            `json:"name"`
	Mode            string            `json:"mode"`   // eval | script | version | repl-eof | special-hush
	Expect          string            `json:"expect"` // output | agreement | marker | version | clean-exit | divergence-table | yggdrasil-parity
	Expr            string            `json:"expr"`
	Program         string            `json:"program"`
	Golden          string            `json:"golden"`
	Marker          string            `json:"marker"`
	Contains        string            `json:"contains"`
	Doc             string            `json:"doc"`
	KnownDivergence string            `json:"known_divergence"`
	Heavy           bool              `json:"heavy"`
	Cwd             string            `json:"cwd"`
	Table           map[string]string `json:"table"`
	ShakeFiles      string            `json:"shake_files"`
	Group           string            `json:"group"`
	Kernels         []string          `json:"kernels"`
}

func optionalTemplate(xs []string) kl.Obj {
	if xs == nil {
		return kl.False
	}
	return shenStrings(xs)
}

func buildArgv(impl Impl, c aCase, programsDir string) []string {
	cfg := impl.Cfg
	file, literal := "", "{literal}"
	if c.Mode == "script" {
		prog := c.Program
		if !filepath.IsAbs(prog) {
			prog = filepath.Join(programsDir, prog)
		}
		file, _ = filepath.Abs(prog)
		if len(cfg.MatrixScript) > 0 {
			literal = shenLiteral(file)
		}
	}
	values := shenStrings([]string{impl.Bin, c.Expr, file, literal})
	templates := listObjects([]kl.Obj{shenStrings(cfg.Eval), shenStrings(cfg.Script), optionalTemplate(cfg.Version), optionalTemplate(cfg.Repl)})
	return stringList(shenCall("bf.adapter-command", kl.MakeString(c.Mode), values, templates, shenStrings(cfg.Launcher)))
}

func shenLiteral(text string) string {
	parts := strings.Split(text, "\"")
	if len(parts) == 1 {
		return "\"" + text + "\""
	}
	return "(@s \"" + strings.Join(parts, "\" (n->string 34) \"") + "\")"
}
