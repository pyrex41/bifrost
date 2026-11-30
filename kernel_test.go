package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Support accumulates: every full port defaults to the newest kernel and keeps
// the one it ran before.
func TestEveryAdapterStillSupports434(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range a.names() {
		for _, want := range []string{"", "43.4", "43.7"} {
			t.Setenv(kernelEnv, want)
			cfg, err := a.effectiveForPlatform(name, "linux")
			if name == "shen-scheme" && want == "43.7" {
				if err == nil || !strings.Contains(err.Error(), "supports 43.4") {
					t.Errorf("shen-scheme on 43.7: err = %v, want an unsupported-kernel error", err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s %s=%q: %v", name, kernelEnv, want, err)
				continue
			}
			expect := want
			if expect == "" {
				expect = "43.7"
				if name == "shen-scheme" {
					expect = "43.4"
				}
			}
			if name == "shen-joy" {
				expect = "bounded-" + expect + "-subset"
			}
			if cfg.Kernel != expect {
				t.Errorf("%s %s=%q: kernel %q, want %q", name, kernelEnv, want, cfg.Kernel, expect)
			}
		}
	}
}

// An override changes only what it names.
func TestKernelOverridesMergeOverTheAdapter(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(kernelEnv, "43.4")
	goPort, err := a.effectiveForPlatform("shen-go", "linux")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"go", "build", "-tags", "shen43.4", "-o", "{out}", "./cmd/shen"}
	if !reflect.DeepEqual(goPort.Build.Argv, want) || goPort.Build.Cwd != "../shen-go" || goPort.Build.Out != ".bin/shen-go" {
		t.Errorf("shen-go 43.4 build = %#v", goPort.Build)
	}
	jit, err := a.effectiveForPlatform("shen-jit", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if jit.Install.Ref != "246e4f9046ae6fdcfee6eb071827577c350ae7c5" || jit.Install.Git != "https://github.com/tizoc/shen-jit" || jit.Install.Method != "git-build" {
		t.Errorf("shen-jit 43.4 install = %#v", jit.Install)
	}
}

func TestUnsupportedKernelIsSkippedNotCompared(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(kernelEnv, "43.7")
	available, skipped := a.discover(map[string]bool{"shen-scheme": true})
	if len(available) != 0 || !strings.HasPrefix(skipped["shen-scheme"], "does not support SHEN_KERNEL=43.7") {
		t.Fatalf("available = %v, skipped = %v", available, skipped)
	}
}

// A first boot may print build messages before the version, and a build for
// another kernel must not pass for the one asked for.
func TestLauncherKernelMatchesReadsTheLastLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX launcher scripts")
	}
	bin := filepath.Join(t.TempDir(), "shen")
	script := "#!/bin/sh\necho 'Precompiling packages...' >&2\necho '\"43.4\"'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := Adapter{Eval: []string{"{bin}", "eval", "-e", "{expr}"}, Kernel: "43.4"}
	if !launcherKernelMatches(cfg, bin) {
		t.Fatal("a 43.4 launcher with build messages was refused")
	}
	cfg.Kernel = "43.7"
	if launcherKernelMatches(cfg, bin) {
		t.Fatal("a 43.4 launcher passed as 43.7")
	}
}

// An earlier release already on disk is not "installed": install moves it to
// the adapter's pin and builds that.
func TestInstallReplacesALauncherOnAnOlderKernel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX launcher scripts")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	launcher := filepath.Join(src, "bin", "shen")
	if err := os.MkdirAll(filepath.Dir(launcher), 0o755); err != nil {
		t.Fatal(err)
	}
	release := func(kernel string) string {
		if err := os.WriteFile(launcher, []byte("#!/bin/sh\necho "+kernel+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitRun(t, src, "add", "bin/shen")
		gitRun(t, src, "commit", "-q", "-m", kernel)
		return gitRun(t, src, "rev-parse", "HEAD")
	}
	gitRun(t, src, "init", "-q", "-b", "main")
	release("43.4")
	clone := filepath.Join(tmp, "shen-go")
	gitRun(t, tmp, "clone", "-q", src, clone)
	pin := release("43.7")
	built := filepath.Join(clone, "bin", "shen")
	cfg := Adapter{
		DefaultPaths: []string{built}, Kernel: "43.7", Eval: []string{"{bin}", "eval", "-e", "{expr}"},
		Build:   &BuildRecipe{Cwd: clone, Argv: []string{"git", "--version"}},
		Install: &InstallSpec{Method: "git-build", Git: src, Ref: pin, Needs: []string{"git"}},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := &Adapters{raw: map[string]json.RawMessage{"shen-go": raw}, baseDir: tmp}
	if code := cmdInstall([]string{"shen-go"}, a); code != 0 {
		t.Fatalf("install exit = %d", code)
	}
	if got := gitRun(t, clone, "rev-parse", "HEAD"); got != pin {
		t.Fatalf("clone at %s, want the pin %s", got, pin)
	}
	if !launcherKernelMatches(cfg, built) {
		t.Fatal("launcher still on the older kernel")
	}
}
