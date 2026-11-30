package main

import (
	"os"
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
