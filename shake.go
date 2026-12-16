package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pyrex41/shen-go/kl"
)

// Each Yggdrasil build target maps onto the impl column it runs on, so shake
// results line up with the normal matrix. All Bifrost ports have a
// Yggdrasil builder.
//
// The `julia` target is special: shen-julia's stand-alone artifact AOT-compiles
// the shaken kernel+user KL into baked Julia methods and (per builders.json)
// bakes a per-program sysimage via PackageCompiler — the Julia analogue of the
// Lisp saved image / Go-Rust native binary. That bake costs minutes, so the
// shake timeout below is generous. The `scheme` target compiles the shaken slice
// with shen-scheme's own kl->scheme into a self-contained Chez artifact; the
// `swift` target drives the shen-swift tree-walking interpreter on the slice
// (boot a ~200-line shaken kernel instead of the full ~2500-line kernel).
var targetToImpl = map[string]string{
	"lisp": "shen-cl", "lua": "shen-lua", "go": "shen-go",
	"joy":    "shen-joy",
	"erlang": "shen-erl", "rust": "shen-rust", "js": "ShenScript", "julia": "shen-julia",
	"scheme": "shen-scheme", "swift": "shen-swift",
	"truffle": "shen-truffle",
	"c":       "shen-c",
	"jit":     "shen-jit",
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
		return caseResult{PerImpl: results, Verdict: "PASS",
			Detail: "SKIPPED: yggdrasil CLI not found (go install github.com/pyrex41/yggdrasil@latest, or set $YGGDRASIL_BIN / $BIFROST_YGGDRASIL_DIR)"}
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
		argv := append(append([]string{}, ygg...), "run", prog, out, "--target", target)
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

	// Decide the verdict over targets that actually ran.
	ran := map[string]*implResult{}
	for n, r := range results {
		if r.Status == "PASS" || r.Status == "FAIL" {
			ran[n] = r
		}
	}
	if len(ran) == 0 {
		return caseResult{PerImpl: results, Verdict: "PASS", Detail: "SKIPPED: no buildable targets available"}
	}
	for _, n := range sortedKeys(ran) {
		if ran[n].Status == "FAIL" {
			var bad []string
			for _, m := range sortedKeys(ran) {
				if ran[m].Status == "FAIL" {
					bad = append(bad, fmt.Sprintf("%s(%s)", m, ran[m].Norm))
				}
			}
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "artifact build/run failed: " + strings.Join(bad, ", ")}
		}
	}
	norms := map[string]string{}
	for n, r := range ran {
		norms[n] = r.Norm
	}
	if len(distinctValues(norms)) > 1 {
		setAll(ran, "FAIL")
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "shaken artifacts DISAGREE: " + bucketDetail(norms)}
	}
	var one string
	for _, v := range norms {
		one = v
		break
	}
	if c.Marker != "" && !strings.Contains(one, c.Marker) {
		setAll(ran, "FAIL")
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: fmt.Sprintf("shaken artifacts agree but marker %q absent", c.Marker)}
	}
	return caseResult{PerImpl: results, Verdict: "PASS",
		Detail: fmt.Sprintf("shaken artifacts BYTE-IDENTICAL across %d targets (%s)", len(ran), strings.Join(sortedKeys(ran), ", "))}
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

// runYggdrasilParity shakes the program on EACH available host (via the Go
// yggdrasil CLI's --host) and asserts the produced kernel.kl + manifest are
// byte-identical across hosts (the user KL differs only by gensym counter, so
// it is not compared).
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
	ygg := resolveYggdrasil()
	repo := yggdrasilRepoDir()
	// shake_files is a JSON array literal like ["tests/fib.shen"]; take the first.
	rel := "tests/fib.shen"
	if c.ShakeFiles != "" {
		s := strings.Trim(c.ShakeFiles, "[]")
		if i := strings.IndexByte(s, '"'); i >= 0 {
			s = s[i+1:]
			if j := strings.IndexByte(s, '"'); j >= 0 {
				rel = s[:j]
			}
		}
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
	type dig struct {
		kernel, manifest string
		user             map[string]string
	}
	digs := map[string]dig{}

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
		out := filepath.Join(tmp, name)
		launcher := append(append([]string{}, im.Cfg.Launcher...), im.Bin)
		argv := append(append([]string{}, ygg...),
			"shake", prog, out, "--host", strings.Join(launcher, " "))
		if name == "shen-lua" {
			argv = append(argv, "--eval-style", "positional")
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeoutHeavy)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Stderr = os.Stderr
		err := cmd.Run()
		cancel()
		r := results[name]
		kpath, mpath := filepath.Join(out, "kernel.kl"), filepath.Join(out, "yggdrasil.manifest")
		if err != nil || !fileNonEmpty(kpath) || !fileNonEmpty(mpath) {
			r.Status, r.Norm = "FAIL", "no/empty artefacts"
			continue
		}
		kd, md := md5File(kpath), md5File(mpath)
		user := map[string]string{}
		if strictUsers {
			var readErr error
			user, readErr = readUserArtifacts(out, mpath)
			if readErr != nil {
				r.Status, r.Norm = "FAIL", readErr.Error()
				continue
			}
		}
		digs[name] = dig{kd, md, user}
		r.Status, r.Norm = "PASS", kd[:8]+"/"+md[:8]
		if strictUsers {
			repeatOut := out + ".repeat"
			repeatCtx, repeatCancel := context.WithTimeout(context.Background(), timeoutHeavy)
			repeatArgv := append([]string{}, argv...)
			for i := range repeatArgv {
				if repeatArgv[i] == out {
					repeatArgv[i] = repeatOut
				}
			}
			repeatCmd := exec.CommandContext(repeatCtx, repeatArgv[0], repeatArgv[1:]...)
			repeatErr := repeatCmd.Run()
			repeatCancel()
			if repeatErr != nil || md5File(filepath.Join(repeatOut, "kernel.kl")) != kd || md5File(filepath.Join(repeatOut, "yggdrasil.manifest")) != md {
				r.Status, r.Norm = "FAIL", "same-host repeated build is not deterministic"
				continue
			}
			repeatUser, readErr := readUserArtifacts(repeatOut, filepath.Join(repeatOut, "yggdrasil.manifest"))
			if readErr != nil || !sameStringMap(user, repeatUser) {
				r.Status, r.Norm = "FAIL", "same-host repeated user KLambda differs"
				continue
			}
		}
	}
	if len(digs) == 0 {
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "no host produced stage-1 artefacts"}
	}
	if strictUsers {
		for _, n := range sortedImpls(available) {
			if results[n].Status == "SKIP" {
				return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "strict user-KL parity unavailable on host " + n}
			}
		}
	}
	// Any FAIL among the impls that ran?
	for _, n := range sortedKeys(results) {
		if results[n].Status == "FAIL" {
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "some hosts produced no/empty stage-1 artefacts"}
		}
	}
	distinct := map[string]bool{}
	for _, d := range digs {
		distinct[d.kernel+"/"+d.manifest] = true
	}
	if len(distinct) > 1 {
		setAll(results, "FAIL")
		var parts []string
		for _, n := range sortedKeys2map(digs) {
			parts = append(parts, fmt.Sprintf("%s=%s/%s", n, digs[n].kernel[:8], digs[n].manifest[:8]))
		}
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "kernel.kl/manifest digests disagree: " + strings.Join(parts, "; ")}
	}
	var sample dig
	for _, d := range digs {
		sample = d
		break
	}
	if strictUsers {
		if len(digs) < 2 {
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "strict user-KL parity requires at least two successful hosts"}
		}
		var first dig
		for _, d := range digs {
			first = d
			break
		}
		for _, n := range sortedKeys2map(digs) {
			if !sameScope(first.user, digs[n].user) {
				setAll(results, "FAIL")
				return caseResult{PerImpl: results, Verdict: "FAIL", Detail: "normalized user KLambda differs across hosts"}
			}
		}
	}
	if len(digs) == 1 {
		return caseResult{PerImpl: results, Verdict: "PASS",
			Detail: fmt.Sprintf("one host on this kernel, so nothing was compared (kernel md5 %s, manifest md5 %s)", sample.kernel[:8], sample.manifest[:8])}
	}
	return caseResult{PerImpl: results, Verdict: "PASS",
		Detail: fmt.Sprintf("kernel.kl + yggdrasil.manifest BYTE-IDENTICAL across %d hosts (kernel md5 %s, manifest md5 %s)", len(digs), sample.kernel[:8], sample.manifest[:8])}
}

// Keep literal tokens byte-exact. The Shen controller uses lexical indices
// for bound names and never evaluates generated or user forms.
func (x *klNode) data() kl.Obj {
	if x.atom != "" {
		return kl.MakeString(x.atom)
	}
	v := kl.Nil
	for i := len(x.list) - 1; i >= 0; i-- {
		v = kl.Cons(x.list[i].data(), v)
	}
	return v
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
	return canonicalKL(shenCall("bf.scope-body", root.data(), kl.Nil))
}

type klNode struct {
	atom string
	list []*klNode
}

func parseKL(s string) (*klNode, bool) {
	tokens := tokenizeKL(s)
	if tokens == nil {
		return nil, false
	}
	index := new(int)
	var forms []*klNode
	for *index < len(tokens) {
		form, ok := parseKLTokens(tokens, index)
		if !ok {
			return nil, false
		}
		forms = append(forms, form)
	}
	return &klNode{list: forms}, len(forms) > 0
}
func tokenizeKL(s string) []string {
	var out []string
	var b strings.Builder
	quoted := false
	for _, r := range s {
		if quoted {
			b.WriteRune(r)
			if r == '"' {
				quoted = false
			}
			continue
		}
		if r == '"' {
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
			quoted = true
			b.WriteRune(r)
		} else if unicode.IsSpace(r) || r == '(' || r == ')' {
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
			if r == '(' || r == ')' {
				out = append(out, string(r))
			}
		} else {
			b.WriteRune(r)
		}
	}
	if quoted {
		return nil
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}
func parseKLTokens(t []string, i *int) (*klNode, bool) {
	if *i >= len(t) {
		return nil, false
	}
	if t[*i] == ")" {
		return nil, false
	}
	if t[*i] != "(" {
		x := &klNode{atom: t[*i]}
		*i++
		return x, true
	}
	*i++
	var l []*klNode
	for *i < len(t) && t[*i] != ")" {
		x, ok := parseKLTokens(t, i)
		if !ok {
			return nil, false
		}
		l = append(l, x)
	}
	if *i >= len(t) {
		return nil, false
	}
	*i++
	return &klNode{list: l}, true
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
	declared := map[string]bool{}
	for _, form := range root.list {
		if len(form.list) == 0 || form.list[0].atom != `"user"` {
			continue
		}
		if len(form.list) < 2 {
			return nil, fmt.Errorf("empty user record")
		}
		for _, item := range form.list[1:] {
			if !strings.HasPrefix(item.atom, `"`) || !strings.HasSuffix(item.atom, `"`) {
				return nil, fmt.Errorf("invalid user artifact")
			}
			name := strings.Trim(item.atom, `"`)
			if name == "kernel.kl" || !filepath.IsLocal(name) || filepath.Base(name) != name || !strings.HasSuffix(name, ".kl") || declared[name] {
				return nil, fmt.Errorf("invalid user artifact name")
			}
			declared[name] = true
		}
	}
	if len(declared) == 0 {
		return nil, fmt.Errorf("manifest declares no user artifacts")
	}
	result := map[string]string{}
	for name := range declared {
		path := filepath.Join(dir, name)
		data, readErr := os.ReadFile(path)
		if readErr != nil || len(data) == 0 {
			return nil, fmt.Errorf("missing or empty user artifact %s", name)
		}
		parsed, valid := parseKL(string(data))
		if !valid || !allKLForms(parsed) {
			return nil, fmt.Errorf("malformed user artifact %s", name)
		}
		result[name] = string(data)
	}
	return result, nil
}

func allKLForms(root *klNode) bool {
	if root == nil || len(root.list) == 0 {
		return false
	}
	for _, form := range root.list {
		if form == nil || form.atom != "" || len(form.list) == 0 {
			return false
		}
	}
	return true
}
func sameScope(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if v != b[k] && normalizedKL(v) != normalizedKL(b[k]) {
			return false
		}
	}
	return true
}
func sameStringMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
func fileNonEmpty(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Size() > 0
}
func md5File(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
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
