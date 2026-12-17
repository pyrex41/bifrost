package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed shen/prove/thorn-audit.shen
var thornAudit []byte

func cmdProve(args []string, a *Adapters) int {
	fs := newFlagSet("bifrost prove")
	cache := fs.Bool("optimize", false, "enable THORN's per-query failure cache")
	compare := fs.Bool("compare", false, "check each query and proof against stock THORN")
	target := fs.String("compile", "", "build a standalone closed solver at a new path")
	shake := fs.Bool("yggdrasil", false, "export user KLambda before solving")
	if fs.Parse(proofReorderArgs(args, "compile")) != nil || fs.NArg() != 1 || (*compare && *target != "") {
		fmt.Fprintln(os.Stderr, "usage: bifrost prove PROBLEM.shen [--optimize] [--compare | --compile FILE] [--yggdrasil]")
		return 2
	}
	root := os.Getenv("BIFROST_THORN_DIR")
	if root == "" {
		cfg, err := a.effectiveForKernel("shen-jit", platformKey(), "43.9")
		if err != nil || cfg.Build == nil || cfg.Build.Cwd == "" {
			fmt.Fprintln(os.Stderr, "bifrost: set BIFROST_THORN_DIR to a built shen-thorn checkout")
			return 2
		}
		root = cfg.Build.Cwd
		if !filepath.IsAbs(root) {
			root = filepath.Join(a.baseDir, root)
		}
	}
	root, err := filepath.Abs(root)
	if err == nil {
		err = prove(root, fs.Arg(0), *target, *cache, *compare, *shake)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost prove:", err)
		return 1
	}
	return 0
}

// A fresh directory prevents a previous query's prf.txt from certifying a run.
func thornRun(dir string, argv ...string) (string, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "SHEN_KERNEL=43.9")
	b, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", filepath.Base(argv[0]), err, b)
	}
	return string(b), nil
}

func prove(root, source, target string, cache, compare, shake bool) error {
	src, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	prover := filepath.Join(root, "build", "prover")
	stlib := filepath.Join(root, ".deps", "jit", "shen-jit-stlib")
	setup := filepath.Join(root, "tests", "thorn-setup.shen")
	compiler := []string{filepath.Join(root, "build", "shen-thorn"), "compile", "--closed"}
	// Keep explicit BIFROST_THORN_DIR overrides for the original PR 28 layout.
	legacy := filepath.Join(root, "build", "shen-jit-thorn")
	if _, err := os.Stat(legacy); err == nil {
		if _, err := os.Stat(prover); os.IsNotExist(err) {
			prover = legacy
			stlib = filepath.Join(root, "build", "shen-jit-stlib")
			if _, err := os.Stat(setup); os.IsNotExist(err) {
				setup = filepath.Join(root, "tools", "thorn-setup.shen")
			}
			compiler = []string{prover, "script", filepath.Join(root, "tools", "thorn-compile.shen"), "--closed"}
		}
	}
	ver, err := thornRun(root, prover, "eval", "-e", "(version)")
	if err != nil {
		return fmt.Errorf("run make in the shen-thorn checkout at %s: %w", root, err)
	}
	if strings.Trim(strings.TrimSpace(ver), "\"") != "43.9" {
		return fmt.Errorf("expected THORN kernel 43.9, got %q", ver)
	}
	work, err := os.MkdirTemp("", "bifrost-thorn-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	input := src
	if shake {
		ygg := resolveYggdrasil()
		if len(ygg) == 0 {
			return fmt.Errorf("Yggdrasil unavailable, set BIFROST_YGGDRASIL_BIN")
		}
		export := filepath.Join(work, "export")
		if _, err := thornRun(work, append(ygg, "shake", src, export, "--host", prover, "--kernel", "43.9")...); err != nil {
			return err
		}
		manifest, err := os.ReadFile(filepath.Join(export, "yggdrasil.manifest.txt"))
		if err != nil {
			return err
		}
		input = ""
		for _, line := range strings.Split(string(manifest), "\n") {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "user="); ok {
				if input != "" || !filepath.IsLocal(name) || filepath.Base(name) != name || filepath.Ext(name) != ".kl" {
					return fmt.Errorf("expected a single user KL file")
				}
				input = filepath.Join(export, name)
			}
		}
		if input == "" {
			return fmt.Errorf("missing user KL in manifest")
		}
	}
	if target != "" {
		dest, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			return fmt.Errorf("choose a new executable path: %s", dest)
		}
		args := compiler
		if cache {
			args = append(args, "--cache")
		}
		args = append(args, input)
		if prover != legacy {
			args = append(args, "-o")
		}
		if _, err := thornRun(work, append(args, dest)...); err != nil {
			return err
		}
		if f, err := os.Stat(dest); err != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			return fmt.Errorf("compiler produced no executable")
		}
		fmt.Println(dest)
		return nil
	}
	audit := filepath.Join(work, "audit.shen")
	if err := os.WriteFile(audit, thornAudit, 0600); err != nil {
		return err
	}
	args := []string{prover, "eval", "-l", audit}
	if cache {
		args = append(args, "-e", "(thorn.memo.configure auto auto auto)")
	}
	run, err := thornRun(work, append(args, "-l", input)...)
	if err != nil {
		return err
	}
	fmt.Print(run)
	lines := thornRecords(run)
	if compare {
		stock := filepath.Join(work, "stock")
		if err := os.Mkdir(stock, 0700); err != nil {
			return err
		}
		for _, name := range []string{"datatypes.shen", "THORN20.shen"} {
			b, err := os.ReadFile(filepath.Join(root, ".deps", "kernel", "lib", "thorn", name))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(stock, name), b, 0600); err != nil {
				return err
			}
		}
		ref, err := thornRun(stock, stlib, "eval", "-l", setup, "-l", audit, "-l", src)
		if err != nil {
			return err
		}
		if !slices.Equal(lines, thornRecords(ref)) {
			return fmt.Errorf("stock results differ: %v", thornRecords(ref))
		}
	}
	return verifyThorn(work, data, lines, compare)
}

func verifyThorn(work string, data []byte, lines []string, compare bool) error {
	n, missed := 0, 0
	for i, line := range lines {
		if !inferenceLine.MatchString(line) {
			if i == 0 || !inferenceLine.MatchString(lines[i-1]) {
				return fmt.Errorf("unexpected THORN outcome: %s", line)
			}
			missed++
			continue
		}
		n++
		name := fmt.Sprintf("proof-%d", n)
		proof, err := os.ReadFile(filepath.Join(work, name))
		unproved := i+1 < len(lines) && strings.HasSuffix(lines[i+1], " is unproved")
		if err != nil || (len(proof) == 0) != unproved {
			return fmt.Errorf("missing or inconsistent proof for query %d", n)
		}
		if compare {
			ref, err := os.ReadFile(filepath.Join(work, "stock", name))
			if err != nil || !sameThornProof(ref, proof, data) {
				return fmt.Errorf("stock proof differs for query %d", n)
			}
		}
	}
	if n == 0 {
		return fmt.Errorf("no THORN queries reported")
	}
	if compare {
		fmt.Printf("Stock agrees on %d queries (%d unproved)\n", n, missed)
	}
	if missed > 0 {
		return fmt.Errorf("%d of %d queries unproved", missed, n)
	}
	out, err := os.MkdirTemp(".", "thorn-proofs-")
	if err != nil {
		return err
	}
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("proof-%d", i)
		b, err := os.ReadFile(filepath.Join(work, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, name), b, 0600); err != nil {
			return err
		}
	}
	fmt.Println("Proofs:", out)
	return nil
}

var inferenceLine = regexp.MustCompile(`^[0-9]+ inferences, equality = (true|false)$`)

func thornRecords(text string) []string {
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if inferenceLine.MatchString(line) || strings.HasSuffix(line, " is unproved") {
			rows = append(rows, line)
		}
	}
	return rows
}

// THORN generates fresh c/f/x names. Permit only one consistent offset per
// prefix and require exact bytes if the source can introduce similar names.
var ambiguousNames = regexp.MustCompile(`[cfx][0-9]|\b(intern|concat|gensym|load)\b`)
var generatedName = regexp.MustCompile(`\b[cfx][0-9]+\b`)

func sameThornProof(a, b, src []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	if ambiguousNames.Match(src) {
		return false
	}
	offsets := map[byte]int{}
	for {
		i, j := generatedName.FindIndex(a), generatedName.FindIndex(b)
		if i == nil || j == nil {
			return bytes.Equal(a, b)
		}
		if !bytes.Equal(a[:i[0]+1], b[:j[0]+1]) {
			return false
		}
		prefix := a[i[0]]
		x, ex := strconv.Atoi(string(a[i[0]+1 : i[1]]))
		y, ey := strconv.Atoi(string(b[j[0]+1 : j[1]]))
		if ex != nil || ey != nil {
			return false
		}
		if delta, ok := offsets[prefix]; ok && delta != y-x {
			return false
		}
		offsets[prefix] = y - x
		a, b = a[i[1]:], b[j[1]:]
	}
}
