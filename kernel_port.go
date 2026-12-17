package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Port-owned data only. The port remains responsible for compilation.
type portProfile struct {
	Schema int
	Name   string
	Groups []struct {
		Source      string
		Files       []string
		Layers      []string
		OnlyChanged bool `json:"only_changed"`
		Reindent    bool
	}
}

func kernelPort(args []string) int {
	if len(args) > 0 && args[0] == "upgrade" {
		return kernelUpgrade(args[1:])
	}
	const usage = "usage: bifrost kernel review|compose|check --kernel DIR [--previous DIR] [--out DIR] [--shared DIR] PORT...\n       bifrost kernel upgrade VERSION --sha256 HEX --out NEW [--all | PORT...]"
	if len(args) == 0 || (args[0] != "review" && args[0] != "compose" && args[0] != "check") {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	mode := args[0]
	fs := flag.NewFlagSet("kernel "+mode, flag.ContinueOnError)
	kernel := fs.String("kernel", "", "candidate kernel source tree")
	old := fs.String("previous", "", "previous source tree for review")
	out := fs.String("out", "", "parent of per-port output directories")
	runner := fs.String("runner", "", "check a single generated probe per port with this executable")
	var prefix []string
	fs.Func("runner-arg", "argument before the probe path (repeatable)", func(s string) error { prefix = append(prefix, s); return nil })
	shared := fs.String("shared", "", "root of shared layers")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if (*runner != "" && mode != "check") || (*runner == "" && len(prefix) > 0) || fs.NArg() == 0 || *kernel == "" || (mode == "review") != (*old != "") || (mode == "review") != (*out == "") {
		fs.Usage()
		return 2
	}
	tool := os.Getenv("COMPOSE")
	if tool == "" {
		tool = "shen-compose"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	v, err := exec.CommandContext(ctx, tool, "--version").Output()
	if err != nil || strings.TrimSpace(string(v)) != "shen-compose 0.4.0" {
		fmt.Fprintln(os.Stderr, "set COMPOSE to shen-compose 0.4.0", err)
		return 2
	}
	var candidate string
	for _, dir := range []string{*kernel, *old} {
		if dir == "" {
			continue
		}
		version, err := os.ReadFile(filepath.Join(dir, "VERSION"))
		if err != nil || len(bytes.TrimSpace(version)) == 0 {
			fmt.Fprintln(os.Stderr, "missing kernel VERSION in", dir)
			return 2
		}
		if dir == *kernel {
			candidate = strings.TrimSpace(string(version))
		}
		fmt.Fprintln(os.Stderr, dir, strings.TrimSpace(string(version)))
	}
	status := 0
	seen := map[string]bool{}
	for _, root := range fs.Args() {
		if err := composePort(ctx, mode, tool, root, *kernel, *old, *out, *shared, seen, probeRunner{*runner, prefix, candidate}); err != nil {
			fmt.Fprintln(os.Stderr, root, err)
			status = 1
		} else {
			fmt.Println(root, mode, "OK")
		}
	}
	return status
}

func portName(s string) bool {
	return filepath.IsLocal(s) && filepath.Base(s) == s && s != "." && !strings.HasPrefix(s, "-")
}

func composePort(ctx context.Context, mode, tool, root, kernel, old, out, shared string, seen map[string]bool, runner probeRunner) error {
	data, err := os.ReadFile(filepath.Join(root, "bifrost-port.json"))
	if err != nil {
		return err
	}
	var p portProfile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || p.Schema != 1 || !portName(p.Name) || len(p.Groups) == 0 || seen[p.Name] {
		return fmt.Errorf("invalid or duplicate port profile %q", p.Name)
	}
	seen[p.Name] = true
	dest := filepath.Join(out, p.Name)
	var stage string
	if mode != "review" {
		if mode == "compose" {
			if err := os.MkdirAll(out, 0755); err != nil {
				return err
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				return fmt.Errorf("need a new destination %s", dest)
			}
		}
		parent := ""
		if mode == "compose" {
			parent = out
		}
		stage, err = os.MkdirTemp(parent, ".compose-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
	}
	names := map[string]bool{}
	var changed bool
	for _, g := range p.Groups {
		if !filepath.IsLocal(g.Source) || len(g.Files) == 0 || len(g.Layers) == 0 {
			return fmt.Errorf("invalid group %q", g.Source)
		}
		args := []string{"--source", filepath.Join(kernel, g.Source)}
		for _, f := range g.Files {
			if !portName(f) || !strings.HasSuffix(f, ".shen") || names[f] {
				return fmt.Errorf("invalid or duplicate output %q", f)
			}
			names[f] = true
			args = append(args, "--file", f)
		}
		for _, l := range g.Layers {
			dir := root
			if strings.HasPrefix(l, "shared:") {
				dir = shared
				l = strings.TrimPrefix(l, "shared:")
				if dir == "" {
					return fmt.Errorf("missing --shared for %s", l)
				}
			}
			if !filepath.IsLocal(l) {
				return fmt.Errorf("invalid layer %q", l)
			}
			args = append(args, "--layer", filepath.Join(dir, l))
		}
		if g.OnlyChanged {
			args = append(args, "--only-changed")
		}
		if g.Reindent {
			args = append(args, "--reindent")
		}
		if mode == "review" {
			args = append(args, "--review-against", filepath.Join(old, g.Source))
		} else {
			args = append(args, "--output", stage)
		}
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Stderr = os.Stderr
		report, err := cmd.Output()
		if mode == "review" && len(bytes.TrimSpace(report)) > 0 {
			fmt.Printf("%s/%s\n%s", p.Name, g.Source, report)
			changed = true
		}
		if err != nil {
			return fmt.Errorf("%s: %w", g.Source, err)
		}
	}
	if changed {
		return fmt.Errorf("upstream edits require review")
	}
	if mode == "review" {
		return nil
	}
	files, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("empty composition")
	}
	if mode == "compose" {
		return os.Rename(stage, dest)
	}
	prior, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	if len(prior) != len(files) {
		return fmt.Errorf("stale inventory in %s", dest)
	}
	for _, f := range files {
		a, err := os.ReadFile(filepath.Join(stage, f.Name()))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(dest, f.Name()))
		if err != nil {
			return err
		}
		if !bytes.Equal(a, b) {
			return fmt.Errorf("stale %s", filepath.Join(dest, f.Name()))
		}
	}
	if runner.exe != "" {
		if len(files) != 1 || filepath.Ext(files[0].Name()) != ".shen" {
			return fmt.Errorf("runner requires one generated Shen probe")
		}
		return runner.run(ctx, p.Name, filepath.Join(stage, files[0].Name()))
	}
	return nil
}

type probeRunner struct {
	exe     string
	args    []string
	version string
}

func (r probeRunner) run(ctx context.Context, name, path string) error {
	marker := "BIFROST-PASS " + name + " " + r.version
	cmd := exec.CommandContext(ctx, r.exe, append(r.args, path)...)
	cmd.Stderr = os.Stderr
	return checkProbe(cmd, marker)
}

func checkProbe(cmd *exec.Cmd, marker string) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	scan := bufio.NewScanner(out)
	found := false
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "BIFROST-PASS ") {
			fmt.Println(line)
		}
		if line == marker {
			found = true
		}
	}
	if err := scan.Err(); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("probe failed: %w", err)
	}
	if !found {
		return fmt.Errorf("missing exact output line %q", marker)
	}
	return nil
}
