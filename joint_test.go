//go:build joint

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit integration build. A missing dependency is always a failure.
func TestSavedImageParity(t *testing.T) {
	root := t.TempDir()
	need := func(key string) string {
		x := os.Getenv(key)
		if !filepath.IsAbs(x) {
			t.Fatalf("%s must be an absolute path", key)
		}
		return x
	}
	run := func(dir string, bin string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 610*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		for i, arg := range args {
			if arg == "--host" && i+1 < len(args) && args[i+1] == os.Getenv("BIFROST_SHEN_JULIA") {
				cmd.Env = append(os.Environ(), "YGGDRASIL_LONG_HOST=1")
			}
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %q: %v\n%s", bin, args, err, out)
		}
		return string(out)
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			t.Fatalf("missing or empty %s: %v", path, err)
		}
		return string(data)
	}
	runner := filepath.Join(root, "execute")
	run("", "go", "build", "-o", runner, "qualification/testdata/execute.go")
	source := read(filepath.Join(need("BIFROST_YGGDRASIL_DIR"), "tests", "fib.shen"))
	if err := os.WriteFile(filepath.Join(root, "fib.shen"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cli := need("BIFROST_YGGDRASIL_BIN")
	image := need("BIFROST_YGGDRASIL_IMAGE")
	hosts := []string{need("BIFROST_SHEN_JIT"), need("BIFROST_SHEN_SCHEME"), need("BIFROST_SHEN_WASM"), need("BIFROST_SHEN_GO")}
	for _, key := range strings.Fields(os.Getenv("BIFROST_EXTRA_HOSTS")) {
		hosts = append(hosts, need(key))
	}
	for i, h := range hosts {
		for _, other := range hosts[:i] {
			a, e := os.Stat(h)
			b, f := os.Stat(other)
			if e != nil || f != nil || os.SameFile(a, b) {
				t.Fatal("distinct hosts required")
			}
		}
	}
	for _, mode := range []string{"slice", "full"} {
		var reference map[string]string
		files := map[string]string{}
		for index, host := range append(hosts, "builtin", "image") {
			label := fmt.Sprintf("%s-%d-%s", mode, index, filepath.Base(host))
			dir := filepath.Join(root, label)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			bin := cli
			args := []string{"shake", "fib.shen", dir}
			if mode == "full" {
				args = append(args, "--no-shake")
			}
			if host == "image" {
				bin = image
			} else {
				args = append(args, "--host", host)
				if host == os.Getenv("BIFROST_SHEN_LUA") {
					args = append(args, "--eval-style", "positional")
				}
			}
			run(root, bin, args...)
			for _, name := range []string{"kernel.kl", "yggdrasil.manifest", "yggdrasil.manifest.txt"} {
				data := read(filepath.Join(dir, name))
				if reference == nil {
					files[name] = data
				} else if data != files[name] {
					t.Fatalf("%s differs in %s", name, label)
				}
			}
			if strings.Contains(files["yggdrasil.manifest.txt"], "shaken=false") != (mode == "full") {
				t.Fatal("incorrect shake mode")
			}
			user, err := readUserArtifacts(dir, filepath.Join(dir, "yggdrasil.manifest"))
			if err != nil || len(user) != 1 || user["fib.kl"] == "" {
				t.Fatalf("%s invalid user artifacts: %v", label, err)
			}
			if reference == nil {
				reference = user
			} else if !sameScope(reference, user) {
				t.Fatalf("%s user KLambda differs", label)
			}
			if got := run(root, runner, dir); got != "fib 20 = 6765\n55\n" {
				t.Fatalf("%s execution: %q", label, got)
			}
			t.Logf("%s verified", label)
		}
	}
}

// The bare saved shaker and the external JIT allocate different bound
// names. Compare the generated controller with both before executing it.
func TestControllerBootstrap(t *testing.T) {
	root := t.TempDir()
	sources, err := filepath.Glob("shen/*.shen")
	if err != nil || len(sources) == 0 {
		t.Fatalf("sources: %v", err)
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, src := range sources {
		if err := os.WriteFile(filepath.Join(root, filepath.Base(src)), []byte(read(src)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"bare", "external"} {
		dest := filepath.Join(root, mode)
		if err := os.Mkdir(dest, 0700); err != nil {
			t.Fatal(err)
		}
		args := []string{"shake", "control.shen", dest}
		bin := os.Getenv("BIFROST_YGGDRASIL_IMAGE")
		if mode == "external" {
			bin = os.Getenv("BIFROST_YGGDRASIL_BIN")
			args = append(args, "--host", os.Getenv("BIFROST_SHEN_JIT"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("%s: %v %.512s", mode, err, output)
		}
		for _, name := range []string{"kernel.kl", "yggdrasil.manifest.txt", "control.kl"} {
			if read(filepath.Join(dest, name)) != read(filepath.Join("shen/generated", name)) {
				t.Fatalf("%s changed %s", mode, name)
			}
		}
		for _, src := range sources {
			name := strings.TrimSuffix(filepath.Base(src), ".shen") + ".kl"
			if name == "control.kl" {
				continue
			}
			have, want := read(filepath.Join(dest, name)), read(filepath.Join("shen/generated", name))
			if have == "" || want == "" || normalizedKL(have) != normalizedKL(want) {
				t.Fatalf("%s changed scope or code in %s", mode, name)
			}
		}
	}
}

// Compare the composed compiler against the original bootstrap on an
// external host. Keep its intermediate .kl files outside both checkouts.
func TestMemoryBootstrap(t *testing.T) {

	repo := os.Getenv("BIFROST_YGGDRASIL_DIR")
	if !filepath.IsAbs(repo) {
		t.Fatal("missing Yggdrasil checkout")
	}
	reference := filepath.Join(t.TempDir(), "original")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, filepath.Join(repo, "scripts/build-reference.sh"), reference).CombinedOutput(); err != nil {
		t.Fatalf("build reference: %v %.512s", err, out)
	}
	files, err := filepath.Glob(filepath.Join(repo, "tests", "*.shen"))
	if err != nil || len(files) < 28 {
		t.Fatalf("fixture corpus: %d files, %v", len(files), err)
	}
	files = append(files, filepath.Join(repo, "yggdrasil.shen"))

	read := func(t *testing.T, path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, src := range files {
		name := filepath.Base(src)
		t.Run(name, func(t *testing.T) {

			var exports []string
			for _, mode := range []string{"memory", "external"} {
				root, dir := t.TempDir(), t.TempDir()
				for _, source := range []string{src, filepath.Join(repo, "tests/lib/tla.shen"), filepath.Join(repo, "tests/lib/election.shen")} {
					dest := filepath.Join(root, filepath.Base(source))
					if source != src {
						dest = filepath.Join(root, "lib", filepath.Base(source))
					}
					if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(dest, []byte(read(t, source)), 0600); err != nil {
						t.Fatal(err)
					}
				}
				exports = append(exports, dir)
				args := []string{"shake", name, dir}
				bin := os.Getenv("BIFROST_YGGDRASIL_IMAGE")
				if mode == "external" {
					bin = reference
					args = append(args, "--host", os.Getenv("BIFROST_SHEN_JIT"))
				}
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				cmd := exec.CommandContext(ctx, bin, args...)
				sibling := filepath.Join(root, strings.TrimSuffix(name, ".shen")+".kl")
				if err := os.WriteFile(sibling, []byte("sentinel"), 0600); err != nil {
					t.Fatal(err)
				}
				cmd.Dir = root
				out, err := cmd.CombinedOutput()
				cancel()
				if unchanged := read(t, sibling) == "sentinel"; unchanged != (mode == "memory") {
					t.Fatalf("%s unexpected intermediate-file behavior", mode)
				}
				if name == "init-order-bad.shen" {
					if err == nil || !strings.Contains(string(out), "FAIL init-order") || fileExists(filepath.Join(dir, "kernel.kl")) {
						t.Fatalf("%s failed rejection: %v %.256s", mode, err, out)
					}
				} else if err != nil {
					t.Fatalf("%s: %v %.256s", mode, err, out)
				}
			}
			if name == "init-order-bad.shen" {
				return
			}
			for _, dir := range exports {
				if _, err := parityFiles(dir, true); err != nil {
					t.Fatal(err)
				}
			}
			entries, err := os.ReadDir(exports[0])
			other, otherErr := os.ReadDir(exports[1])
			if err != nil || otherErr != nil || len(entries) < 4 || len(entries) != len(other) {
				t.Fatal("incomplete exports")
			}
			for i, entry := range entries {
				file := entry.Name()
				if file != other[i].Name() {
					t.Fatal("different output files")
				}
				a, b := read(t, filepath.Join(exports[0], file)), read(t, filepath.Join(exports[1], file))
				if a == "" || b == "" {
					t.Fatalf("empty %s", file)
				}
				if file != "kernel.kl" && strings.HasSuffix(file, ".kl") {
					a, b = normalizedKL(a), normalizedKL(b)
				}
				if a != b {
					t.Errorf("different %s", file)
				}
			}
		})
	}
}
