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
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			t.Fatalf("missing or empty %s: %v", path, err)
		}
		return string(data)
	}
	runner := filepath.Join(root, "execute")
	jointRun(t, "", "go", "build", "-o", runner, "qualification/testdata/execute.go")
	source := read(filepath.Join(jointPath(t, "BIFROST_YGGDRASIL_DIR"), "tests", "fib.shen"))
	if err := os.WriteFile(filepath.Join(root, "fib.shen"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	hosts := jointHosts(t)
	for _, mode := range []string{"slice", "full"} {
		var reference map[string]string
		files := map[string]string{}
		for index, host := range append(hosts, "builtin", "image") {
			label := fmt.Sprintf("%s-%d-%s", mode, index, filepath.Base(host))
			dir := filepath.Join(root, label)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			jointShake(t, root, "fib.shen", dir, mode, host)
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
			if got := jointRun(t, root, runner, dir); got != "fib 20 = 6765\n55\n" {
				t.Fatalf("%s execution: %q", label, got)
			}
			t.Logf("%s verified", label)
		}
	}
}

func jointPath(t *testing.T, key string) string {
	t.Helper()
	path := os.Getenv(key)
	if !filepath.IsAbs(path) {
		t.Fatalf("missing absolute path for %s", key)
	}
	return path
}

func jointRun(t *testing.T, dir, bin string, args ...string) string {
	t.Helper()
	limit := 610 * time.Second
	longHost := ""
	for i, arg := range args {
		if arg == "--host" && i+1 < len(args) && args[i+1] == os.Getenv("BIFROST_SHEN_JULIA") {
			longHost = "1"
			if args[0] == "shake" && args[1] == "generated/yggdrasil.shen" {
				limit = 30 * time.Minute
				longHost = "self"
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	if longHost != "" {
		cmd.Env = append(os.Environ(), "YGGDRASIL_LONG_HOST="+longHost)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %q: %v %.1024s", bin, args, err, out)
	}
	return string(out)
}

func jointShake(t *testing.T, root, source, dir, mode, host string) {
	t.Helper()
	args := []string{"shake", source, dir}
	if mode == "full" {
		args = append(args, "--no-shake")
	}
	bin := jointPath(t, "BIFROST_YGGDRASIL_IMAGE")
	if host != "image" {
		bin = jointPath(t, "BIFROST_YGGDRASIL_BIN")
		args = append(args, "--host", host)
		if host == os.Getenv("BIFROST_SHEN_LUA") {
			args = append(args, "--eval-style", "positional")
		}
	}
	jointRun(t, root, bin, args...)
}

func jointHosts(t *testing.T) []string {
	t.Helper()
	hosts := []string{jointPath(t, "BIFROST_SHEN_JIT"), jointPath(t, "BIFROST_SHEN_SCHEME"), jointPath(t, "BIFROST_SHEN_WASM"), jointPath(t, "BIFROST_SHEN_GO")}
	for _, key := range strings.Fields(os.Getenv("BIFROST_EXTRA_HOSTS")) {
		hosts = append(hosts, jointPath(t, key))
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
	return hosts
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
	runner := filepath.Join(root, "execute")
	if output, err := exec.Command("go", "build", "-o", runner, "qualification/testdata/execute.go").CombinedOutput(); err != nil {
		t.Fatalf("%v %.512s", err, output)
	}
	for _, mode := range []string{"slice", "full"} {
		reference := map[string]string{}
		for i, host := range append([]string{"image", "builtin"}, jointHosts(t)...) {
			label := fmt.Sprintf("%s-%d-%s", mode, i, filepath.Base(host))
			dest := t.TempDir()
			jointShake(t, root, "control.shen", dest, mode, host)
			if read(filepath.Join(dest, "control.kl")) != "" {
				t.Fatalf("%s unexpected control code", label)
			}
			for _, name := range []string{"kernel.kl", "yggdrasil.manifest", "yggdrasil.manifest.txt"} {
				data := read(filepath.Join(dest, name))
				if data == "" {
					t.Fatalf("%s empty %s", label, name)
				}
				if i == 0 {
					reference[name] = data
				}
				if data != reference[name] || (mode == "slice" && name != "yggdrasil.manifest" && data != read(filepath.Join("shen/generated", name))) {
					t.Fatalf("%s changed %s", label, name)
				}
			}
			if strings.Contains(reference["yggdrasil.manifest.txt"], "shaken=false") != (mode == "full") {
				t.Fatal("wrong controller shake mode")
			}
			for _, src := range sources {
				name := strings.TrimSuffix(filepath.Base(src), ".shen") + ".kl"
				if name == "control.kl" {
					continue
				}
				have, want := read(filepath.Join(dest, name)), read(filepath.Join("shen/generated", name))
				if have == "" || want == "" || normalizedKL(have) != normalizedKL(want) {
					t.Fatalf("%s changed scope or code in %s", label, name)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			output, err := exec.CommandContext(ctx, runner, dest, "controller").CombinedOutput()
			cancel()
			if err != nil || string(output) != "bench\n17\nprefix={bin}\nnotice\nskip\ninsufficient\nagree\nartifacts\n5\nFAIL\nPASS\n" {
				t.Fatalf("%s replay: %v %.512s", label, err, output)
			}
			t.Logf("%s controller verified", label)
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

// Each export must itself shake a program in a fresh VM. Execute that
// second-generation artifact independently, with no native fast overrides.
func TestShakerBootstrap(t *testing.T) {
	repo := jointPath(t, "BIFROST_YGGDRASIL_DIR")
	root := t.TempDir()
	engine := filepath.Join(root, "engine")
	execute := filepath.Join(root, "execute")
	jointRun(t, filepath.Join(repo, "scripts/self-artifact-run"), "go", "build", "-o", engine, ".")
	jointRun(t, "", "go", "build", "-o", execute, "qualification/testdata/execute.go")
	for _, name := range []string{"generated/yggdrasil.shen", "tests/fib.shen"} {
		data, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(root, "KLambda"), os.DirFS(filepath.Join(repo, "KLambda"))); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YGGDRASIL_ARTIFACT_ROOT", root)
	downstream := map[string]string{}
	for _, mode := range []string{"slice", "full"} {
		meta := map[string]string{}
		for _, host := range append([]string{"image", "builtin"}, jointHosts(t)...) {
			dir := t.TempDir()
			jointShake(t, root, "generated/yggdrasil.shen", dir, mode, host)
			check := func(ref map[string]string, dir string, files ...string) {
				t.Helper()
				for _, name := range files {
					data, err := os.ReadFile(filepath.Join(dir, name))
					if err != nil || len(data) == 0 {
						t.Fatalf("%s %s missing %s", mode, host, name)
					}
					if old, ok := ref[name]; ok && old != string(data) {
						t.Fatalf("%s %s changed %s", mode, host, name)
					}
					ref[name] = string(data)
				}
			}
			check(meta, dir, "kernel.kl", "yggdrasil.manifest", "yggdrasil.manifest.txt")
			if strings.Contains(meta["yggdrasil.manifest.txt"], "shaken=false") != (mode == "full") {
				t.Fatal("wrong engine shake mode")
			}
			code, err := os.ReadFile(filepath.Join(dir, "yggdrasil.kl"))
			if err != nil || len(code) == 0 {
				t.Fatal("missing shaker")
			}
			want, err := os.ReadFile(filepath.Join(repo, "generated/yggdrasil.kl"))
			if err != nil || normalizedKL(string(code)) != normalizedKL(string(want)) {
				t.Fatalf("%s %s changed shaker", mode, host)
			}
			jointRun(t, root, engine, dir, "seed")
			out := filepath.Join(dir, "downstream")
			check(downstream, out, "kernel.kl", "yggdrasil.manifest", "yggdrasil.manifest.txt", "fib.kl")
			if got := jointRun(t, root, execute, out); got != "fib 20 = 6765\n55\n" {
				t.Fatalf("downstream execution: %q", got)
			}
			t.Logf("%s %s self-export verified", mode, filepath.Base(host))
		}
	}
}
