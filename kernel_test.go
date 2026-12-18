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
		versions := []string{"", "43.4", "43.7"}
		defaultKernel := "43.7"
		if name == "shen-lua" {
			defaultKernel = "43.9"
			versions = append(versions, "43.8", "43.9")
		}
		for _, want := range versions {
			if (name == "shen-wasm" || name == "shen-elisp") && want == "43.4" {
				continue
			}
			t.Setenv(kernelEnv, want)
			cfg, err := a.effectiveForPlatform(name, "linux")
			if err != nil {
				t.Errorf("%s %s=%q: %v", name, kernelEnv, want, err)
				continue
			}
			expect := want
			if expect == "" {
				expect = defaultKernel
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
	t.Setenv(kernelEnv, "99.0")
	available, skipped := a.discover(map[string]bool{"shen-scheme": true})
	if len(available) != 0 || !strings.HasPrefix(skipped["shen-scheme"], "does not support SHEN_KERNEL=99.0") {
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

// shen-cl installs from the official repository on the default kernel and from
// the fork on 43.4, each at a pinned commit.
func TestShenCLInstallPerKernel(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	for kernel, git := range map[string]string{
		"43.7": "https://github.com/Shen-Language/shen-cl",
		"43.4": "https://github.com/pyrex41/shen-cl",
	} {
		t.Setenv(kernelEnv, kernel)
		ad, err := a.effectiveForPlatform("shen-cl", "linux")
		if err != nil {
			t.Fatal(err)
		}
		if ad.Install.Git != git || !isCommitID(ad.Install.Ref) || ad.Install.Method != "git-build" || len(ad.Install.Needs) == 0 {
			t.Errorf("shen-cl %s install = %#v", kernel, ad.Install)
		}
		if len(ad.Build.Steps) == 0 || ad.Build.Cwd != "../shen-cl" {
			t.Errorf("shen-cl %s build = %#v", kernel, ad.Build)
		}
	}
}

// A pin that the checkout's origin does not have is fetched from the pin's
// repository: switching kernels can switch repositories.
func TestInstallFetchesAPinFromAnotherRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX launcher scripts")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin")
	if err := os.MkdirAll(filepath.Join(origin, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	commit := func(repo, kernel string) string {
		if err := os.WriteFile(filepath.Join(repo, "bin", "shen"), []byte("#!/bin/sh\necho "+kernel+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitRun(t, repo, "add", "bin/shen")
		gitRun(t, repo, "commit", "-q", "-m", kernel)
		return gitRun(t, repo, "rev-parse", "HEAD")
	}
	gitRun(t, origin, "init", "-q", "-b", "main")
	commit(origin, "43.4")
	clone := filepath.Join(tmp, "shen-cl")
	other := filepath.Join(tmp, "other")
	gitRun(t, tmp, "clone", "-q", origin, clone)
	gitRun(t, tmp, "clone", "-q", origin, other)
	pin := commit(other, "43.7")
	built := filepath.Join(clone, "bin", "shen")
	cfg := Adapter{
		DefaultPaths: []string{built}, Kernel: "43.7", Eval: []string{"{bin}", "eval", "-e", "{expr}"},
		Build:   &BuildRecipe{Cwd: clone, Argv: []string{"git", "--version"}},
		Install: &InstallSpec{Method: "git-build", Git: other, Ref: pin, Needs: []string{"git"}},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := &Adapters{raw: map[string]json.RawMessage{"shen-cl": raw}, baseDir: tmp}
	if code := cmdInstall([]string{"shen-cl"}, a); code != 0 {
		t.Fatalf("install exit = %d", code)
	}
	if got := gitRun(t, clone, "rev-parse", "HEAD"); got != pin {
		t.Fatalf("clone at %s, want the pin %s", got, pin)
	}
}
