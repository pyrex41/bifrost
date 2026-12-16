package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pyrex41/shen-go/kl"
)

func deployTargets() map[string]string {
	targets := map[string]string{}
	for _, pair := range kl.ListToSlice(shenCall("bf.deploy-targets")) {
		row := stringList(pair)
		targets[row[0]] = row[1]
	}
	return targets
}

const shakeTargetTimeout = 20 * time.Minute // accommodates the julia sysimage bake

// resolveYggdrasil returns the argv prefix to invoke the Go yggdrasil CLI, or
// nil. Order: explicit $BIFROST_YGGDRASIL_BIN/$YGGDRASIL_BIN -> `yggdrasil` on
// PATH -> a sibling dev build (./.bin or $BIFROST_YGGDRASIL_DIR).
func resolveYggdrasil() []string {
	var cands []string
	for _, key := range []string{"BIFROST_YGGDRASIL_BIN", "YGGDRASIL_BIN"} {
		if v := os.Getenv(key); v != "" {
			cands = append(cands, v)
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			abs, _ := filepath.Abs(c)
			return []string{abs}
		}
	}
	if p, err := exec.LookPath("yggdrasil"); err == nil {
		return []string{p}
	}
	cands = nil
	if d := os.Getenv("BIFROST_YGGDRASIL_DIR"); d != "" {
		cands = append(cands, filepath.Join(d, ".bin", "yggdrasil"), filepath.Join(d, "yggdrasil"))
	}
	cwd, _ := os.Getwd()
	cands = append(cands,
		filepath.Join(cwd, "..", "yggdrasil", ".bin", "yggdrasil"),
		filepath.Join(cwd, "..", "yggdrasil", "yggdrasil"))
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			abs, _ := filepath.Abs(c)
			return []string{abs}
		}
	}
	return nil
}

// runShakeCase builds a standalone artifact for each target via the Go yggdrasil
// CLI, runs it, and diffs the artifact outputs (the real stand-alone deploy
// path). Mirrors evaluateCase's return shape so it drops into the matrix.
func runShakeCase(c aCase, available map[string]Impl, s suite, programsDir string) caseResult {
	results := map[string]*implResult{}
	for n := range available {
		results[n] = &implResult{Status: "SKIP"}
	}
	ygg := resolveYggdrasil()
	if ygg == nil {
		return caseResult{PerImpl: results, Verdict: "FAIL",
			Detail: "yggdrasil CLI not found (go install github.com/pyrex41/yggdrasil@latest, or set $YGGDRASIL_BIN / $BIFROST_YGGDRASIL_DIR)"}
	}
	prog := c.Program
	if !filepath.IsAbs(prog) {
		prog = filepath.Join(programsDir, prog)
	}
	prog, _ = filepath.Abs(prog)
	tmp, err := os.MkdirTemp("", "bifrost_goshake_")
	if err != nil {
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: err.Error()}
	}
	defer os.RemoveAll(tmp)

	targetToImpl := deployTargets()
	var targets []string
	for t := range targetToImpl {
		targets = append(targets, t)
	}
	sort.Strings(targets)

	for _, target := range targets {
		impl := targetToImpl[target]
		if _, ok := available[impl]; !ok {
			continue // leaves the column SKIP
		}
		r := results[impl]
		out := filepath.Join(tmp, target)
		argv := append(append([]string{}, ygg...), stringList(shenCall("bf.deploy-command", kl.MakeString(prog), kl.MakeString(out), kl.MakeString(target)))...)
		ctx, cancel := context.WithTimeout(context.Background(), shakeTargetTimeout)
		var buf bytes.Buffer
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Stdout = &buf      // pure artifact stdout (build chatter is on stderr)
		cmd.Stderr = os.Stderr // surface build progress live
		err := cmd.Run()
		cancel()
		if ctx.Err() == context.DeadlineExceeded {
			r.Status, r.Norm, r.Timeout = "FAIL", "timeout", true
			continue
		}
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 3 {
				r.Status, r.Norm = "SKIP", "no-tool" // target toolchain missing
				continue
			}
			r.Status, r.Norm = "FAIL", "build/run-failed"
			continue
		}
		r.Norm, r.Status = normalize(buf.String(), s.ExtraPrefixes), "PASS"
	}

	return deployVerdict(results, c.Marker)
}

func deployVerdict(results map[string]*implResult, marker string) caseResult {
	var rows []kl.Obj
	var bad, names []string
	norms := map[string]string{}
	for _, name := range sortedKeys(results) {
		r := results[name]
		if r.Status == "SKIP" {
			continue
		}
		names = append(names, name)
		norms[name] = r.Norm
		if r.Status != "PASS" {
			bad = append(bad, fmt.Sprintf("%s(%s)", name, r.Norm))
		}
		rows = append(rows, listObjects([]kl.Obj{kl.MakeString(r.Norm), controllerBool(r.Status == "PASS"), controllerBool(strings.Contains(r.Norm, marker))}))
	}
	res := caseResult{PerImpl: results, Verdict: "FAIL"}
	switch kl.GetSymbol(shenCall("bf.deploy-policy", listObjects(rows))) {
	case "failed":
		res.Detail = "artifact build/run failed: " + strings.Join(bad, ", ")
		return res
	case "unavailable", "insufficient":
		res.Detail = "fewer than two buildable targets"
	case "mismatch":
		res.Detail = "shaken artifacts DISAGREE: " + bucketDetail(norms)
	case "absent":
		res.Detail = fmt.Sprintf("shaken artifacts agree but marker %q absent", marker)
	case "agree":
		res.Verdict = "PASS"
		res.Detail = fmt.Sprintf("shaken artifacts BYTE-IDENTICAL across %d targets (%s)", len(names), strings.Join(names, ", "))
		return res
	default:
		panic("invalid deployment verdict")
	}
	for _, n := range names {
		results[n].Status = "FAIL"
	}
	return res
}

// yggdrasilRepoDir resolves the Yggdrasil repo (for tests/fib.shen etc.):
// $BIFROST_YGGDRASIL_DIR, else a sibling ../yggdrasil.
func yggdrasilRepoDir() string {
	if d := os.Getenv("BIFROST_YGGDRASIL_DIR"); d != "" {
		return d
	}
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, "..", "yggdrasil")
}

// Compare compatible stage-one hosts. Strict mode repeats every build,
// compares both manifests and checks user code modulo lexical renaming.
func runYggdrasilParity(c aCase, available map[string]Impl) caseResult {
	// A host on another kernel is refused by the shaker, by design.
	strictUsers := os.Getenv("BIFROST_PARITY_USER_KL") == "1"
	available = availableForCase(c, available)
	if strictUsers && len(available) < 2 {
		return caseResult{Verdict: "FAIL", Detail: "strict parity requires two compatible hosts"}
	}
	results := map[string]*implResult{}
	if len(available) == 0 {
		return caseResult{PerImpl: results, Verdict: "PASS", Detail: "skipped: no matching kernels"}
	}
	for n := range available {
		results[n] = &implResult{Status: "SKIP"}
	}
	var seen []os.FileInfo
	for _, name := range sortedImpls(available) {
		info, err := os.Stat(available[name].Bin)
		if err != nil {
			return caseResult{Verdict: "FAIL", Detail: "unavailable parity host " + name}
		}
		for _, previous := range seen {
			if os.SameFile(previous, info) {
				return caseResult{Verdict: "FAIL", Detail: "duplicate parity host " + name}
			}
		}
		seen = append(seen, info)
	}
	ygg := resolveYggdrasil()
	repo := yggdrasilRepoDir()
	rel := paritySource(c.ShakeFiles)
	if rel == "" {
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "shake_files requires one entry point"}
	}
	prog := filepath.Join(repo, rel)
	if ygg == nil || !fileExists(filepath.Join(repo, "yggdrasil.shen")) || !fileExists(prog) {
		if strictUsers {
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "missing Yggdrasil CLI, repo or fixture"}
		}
		return caseResult{PerImpl: results, Verdict: "PASS",
			Detail: "SKIPPED: yggdrasil CLI or repo not found (set $BIFROST_YGGDRASIL_DIR / $YGGDRASIL_BIN)"}
	}
	tmp, err := os.MkdirTemp("", "bifrost_goparity_")
	if err != nil {
		return caseResult{Verdict: "FAIL", Detail: err.Error()}
	}
	defer os.RemoveAll(tmp)
	var builds []kl.Obj
	var kernelID, manifestID string
	for _, name := range sortedImpls(available) {
		// shen-julia hosts the shake correctly but, with no sysimage, loading
		// yggdrasil + walking the callgraph in the interpreter takes minutes —
		// impractical for this gate. Skip it as a parity HOST (it remains a
		// first-class shake TARGET). Set BIFROST_PARITY_JULIA=1 to include it.
		if name == "shen-julia" && os.Getenv("BIFROST_PARITY_JULIA") == "" {
			results[name].Status = "SKIP"
			results[name].Norm = "host too slow (no sysimage); target only"
			continue
		}
		im := available[name]
		r := results[name]
		run := func(out string) (map[string]string, error) {
			launcher := append(append([]string{}, im.Cfg.Launcher...), im.Bin)
			plan := kl.ListToSlice(shenCall("bf.export-plan", kl.MakeString(name), kl.MakeString(prog), kl.MakeString(out), kl.MakeString(strings.Join(launcher, " "))))
			argv := append(append([]string{}, ygg...), stringList(plan[0])...)
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(kl.GetNumber(plan[1]))*time.Millisecond)
			defer cancel()
			cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
			if plan[2] != kl.Nil {
				cmd.Env = os.Environ()
				for _, pair := range kl.ListToSlice(plan[2]) {
					entry := stringList(pair)
					cmd.Env = append(cmd.Env, entry[0]+"="+entry[1])
				}
			}
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				return nil, err
			}
			return parityFiles(out, strictUsers)
		}
		out := filepath.Join(tmp, name)
		files, err := run(out)
		if err != nil {
			r.Status, r.Norm = "FAIL", err.Error()
			continue
		}
		if strictUsers {
			repeat, err := run(out + ".repeat")
			if err != nil || !maps.Equal(files, repeat) {
				r.Status, r.Norm = "FAIL", "same-host repeated build failed or differs"
				continue
			}
		}
		builds = append(builds, parityRecord(files))
		kernelID = fmt.Sprintf("%x", md5.Sum([]byte(files["kernel.kl"])))[:8]
		manifestID = fmt.Sprintf("%x", md5.Sum([]byte(files["yggdrasil.manifest"])))[:8]
		r.Status, r.Norm = "PASS", kernelID+"/"+manifestID
	}
	for _, n := range sortedKeys(results) {
		if results[n].Status == "FAIL" || (strictUsers && results[n].Status == "SKIP") {
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "stage-1 parity unavailable on host " + n}
		}
	}
	res := caseResult{PerImpl: results, Verdict: "FAIL"}
	switch kl.GetSymbol(shenCall("bf.parity-policy", listObjects(builds))) {
	case "agree":
		res.Verdict = "PASS"
		res.Detail = fmt.Sprintf("kernel.kl + yggdrasil.manifest BYTE-IDENTICAL across %d hosts (kernel md5 %s, manifest md5 %s)", len(builds), kernelID, manifestID)
		return res
	case "users":
		res.Detail = "normalized user KLambda differs across hosts"
	case "report":
		res.Detail = "yggdrasil.manifest.txt differs across hosts"
	case "artifacts":
		res.Detail = "kernel.kl/manifest bytes disagree"
	case "insufficient":
		res.Detail = "parity requires at least two successful hosts"
	default:
		panic("invalid parity verdict")
	}
	for _, r := range results {
		if r.Status == "PASS" {
			r.Status = "FAIL"
		}
	}
	return res
}

func paritySource(raw string) string {
	if raw == "" {
		return "tests/fib.shen"
	}
	var files []string
	if json.Unmarshal([]byte(raw), &files) != nil {
		return ""
	}
	return kl.GetString(shenCall("bf.parity-source", shenStrings(files)))
}

func parityFiles(dir string, strict bool) (map[string]string, error) {
	files := map[string]string{}
	names := []string{"kernel.kl", "yggdrasil.manifest"}
	if strict {
		var err error
		files, err = readUserArtifacts(dir, filepath.Join(dir, names[1]))
		if err != nil {
			return nil, err
		}
		names = append(names, "yggdrasil.manifest.txt")
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(data) == 0 {
			return nil, fmt.Errorf("missing or empty %s", name)
		}
		files[name] = string(data)
	}
	return files, nil
}

func parityRecord(files map[string]string) kl.Obj {
	var users []kl.Obj
	for _, name := range sortedKeys2map(files) {
		if name != "kernel.kl" && name != "yggdrasil.manifest" && name != "yggdrasil.manifest.txt" {
			users = append(users, shenStrings([]string{name, normalizedKL(files[name])}))
		}
	}
	return listObjects([]kl.Obj{kl.MakeString(files["kernel.kl"]), kl.MakeString(files["yggdrasil.manifest"]), kl.MakeString(files["yggdrasil.manifest.txt"]), listObjects(users)})
}

func canonicalKL(v kl.Obj) string {
	if kl.IsString(v) {
		return strconv.Quote(kl.GetString(v))
	}
	if kl.IsNumber(v) {
		return strconv.Itoa(int(kl.GetNumber(v)))
	}
	var words []string
	for _, item := range kl.ListToSlice(v) {
		words = append(words, canonicalKL(item))
	}
	return "(" + strings.Join(words, " ") + ")"
}

func normalizedKL(src string) string {
	root, ok := parseKL(src)
	if !ok {
		return src
	}
	return canonicalKL(shenCall("bf.scope-body", root, kl.Nil))
}

func parseKL(s string) (kl.Obj, bool) {
	forms := shenCall("bf.parse", shenStrings(strings.Split(s, "")))
	return forms, forms != kl.Nil
}

func readUserArtifacts(dir, manifestPath string) (map[string]string, error) {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read manifest")
	}
	root, ok := parseKL(string(b))
	if !ok {
		return nil, fmt.Errorf("malformed manifest")
	}
	declared := stringList(shenCall("bf.users", root, kl.Nil))
	if len(declared) == 0 {
		return nil, fmt.Errorf("manifest declares no valid user artifacts")
	}
	result := map[string]string{}
	for _, name := range declared {
		if !filepath.IsLocal(name) || filepath.Base(name) != name {
			return nil, fmt.Errorf("invalid user artifact name")
		}
		path := filepath.Join(dir, name)
		data, readErr := os.ReadFile(path)
		if readErr != nil || len(data) == 0 {
			return nil, fmt.Errorf("missing or empty user artifact %s", name)
		}
		parsed, valid := parseKL(string(data))
		if !valid || shenCall("bf.forms", parsed) != kl.True {
			return nil, fmt.Errorf("malformed user artifact %s", name)
		}
		result[name] = string(data)
	}
	return result, nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
func fileNonEmpty(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Size() > 0
}
func sortedImpls(m map[string]Impl) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
func sortedKeys2map[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
