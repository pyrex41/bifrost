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
		ctx, cancel := context.WithTimeout(context.Background(), 310*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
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
