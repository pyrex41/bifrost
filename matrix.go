package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// suite bundles the cases to run with where their programs live and the cwd to
// run from. The built-in suite is Bifrost's own corpus (embedded); a project
// supplies its own via a bifrost.suite.json manifest.
type suite struct {
	Name          string
	ProgramsDir   string // "" => embedded corpus
	CasesDir      string // "" => embedded corpus
	InlineCases   []aCase
	Root          string
	DefaultCwd    string
	ExtraPrefixes []string
	AdaptersPath  string
	useEmbedded   bool
}

func defaultSuite() suite {
	return suite{Name: "bifrost", useEmbedded: true}
}

// Both script paths and eval forms opening programs/... must see the same
// immutable corpus, even outside a checkout or beside an unrelated project.
func (s *suite) preparePrograms() (func(), error) {
	if !s.useEmbedded {
		return func() {}, nil
	}
	root, err := os.MkdirTemp("", "bifrost-suite-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(root) }
	if err := os.CopyFS(root, embeddedPrograms); err != nil {
		cleanup()
		return nil, err
	}
	s.Root, s.DefaultCwd, s.ProgramsDir = root, root, filepath.Join(root, "programs")
	return cleanup, nil
}

type manifest struct {
	Name              string   `json:"name"`
	Root              string   `json:"root"`
	ProgramsDir       string   `json:"programs_dir"`
	CasesDir          string   `json:"cases_dir"`
	Cases             []aCase  `json:"cases"`
	DefaultCwd        string   `json:"default_cwd"`
	StripLinePrefixes []string `json:"strip_line_prefixes"`
	Adapters          string   `json:"adapters"`
}

func buildSuiteFromManifest(path string) (suite, error) {
	abs, _ := filepath.Abs(path)
	base := filepath.Dir(abs)
	b, err := os.ReadFile(abs)
	if err != nil {
		return suite{}, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return suite{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	resolve := func(rel, def string) string {
		if rel == "" {
			return def
		}
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(base, rel)
	}
	root := resolve(m.Root, base)
	s := suite{
		Name:          orDefault(m.Name, filepath.Base(base)),
		ProgramsDir:   resolve(m.ProgramsDir, root),
		Root:          root,
		DefaultCwd:    resolve(m.DefaultCwd, root),
		ExtraPrefixes: m.StripLinePrefixes,
		InlineCases:   m.Cases,
	}
	if m.CasesDir != "" {
		s.CasesDir = resolve(m.CasesDir, "")
	}
	if m.Adapters != "" {
		s.AdaptersPath = resolve(m.Adapters, "")
	}
	return s, nil
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// loadCases collects cases for a run: inline (preferred), else a cases dir, else
// the embedded corpus. Heavy cases are dropped unless includeHeavy.
func (s suite) loadCases(includeHeavy bool, only []string) ([]aCase, error) {
	var raw []aCase
	switch {
	case s.InlineCases != nil:
		for _, c := range s.InlineCases {
			if c.Group == "" {
				c.Group = "suite"
			}
			raw = append(raw, c)
		}
	case s.CasesDir != "":
		cs, err := casesFromDir(os.DirFS(s.CasesDir))
		if err != nil {
			return nil, err
		}
		raw = cs
	default:
		cs, err := casesFromDir(mustSub(embeddedCases, "cases"))
		if err != nil {
			return nil, err
		}
		raw = cs
	}
	return selectCases(raw, includeHeavy, only), nil

}

// cwdFor resolves the launcher cwd for a case (per-case > suite default), with
// relative paths against the suite root.
func (s suite) cwdFor(c aCase) string {
	cwd := c.Cwd
	if cwd == "" {
		cwd = s.DefaultCwd
	}
	if cwd == "" {
		return ""
	}
	if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(orDefault(s.Root, "."), cwd)
	}
	abs, _ := filepath.Abs(cwd)
	return abs
}

type implResult struct {
	ProtocolError string
	Raw           string
	Norm          string
	Status        string // PASS | FAIL | DIVERGE | SKIP
	Timeout       bool
	Rc            int
	Ok            bool // for version/clean-exit/marker per-impl checks
}

type caseResult struct {
	PerImpl map[string]*implResult
	Verdict string
	Detail  string
}

// runCaseOnImpl runs one (impl, case) and returns its per-impl result.
func runCaseOnImpl(im Impl, c aCase, s suite, programsDir string, heavyTimeout time.Duration) *implResult {
	to := timeoutDefault
	if c.Heavy {
		to = heavyTimeout
	}
	cwd := s.cwdFor(c)
	switch c.Mode {
	case "version":
		r := runInvocation(buildArgv(im, c, programsDir), to, false, cwd)
		ok := !r.Timeout && strings.Contains(r.Out, c.Contains)
		return &implResult{Raw: r.Out, Norm: normalize(r.Out, s.ExtraPrefixes), Ok: ok, Timeout: r.Timeout, Rc: r.Rc}
	case "repl-eof":
		r := runInvocation(buildArgv(im, c, programsDir), to, true, cwd)
		return &implResult{Raw: r.Out, Norm: normalize(r.Out, s.ExtraPrefixes), Ok: !r.Timeout, Timeout: r.Timeout, Rc: r.Rc}
	default: // eval / script
		script := c.Mode == "script" && len(im.Cfg.MatrixScript) > 0
		if script {
			im.Cfg.Script = im.Cfg.MatrixScript
		}
		r := runInvocation(buildArgv(im, c, programsDir), to, false, cwd)
		return matrixObservation(r, script, c.Mode == "eval" && im.Cfg.QuotedEval, s.ExtraPrefixes)
	}
}

// Preserve raw evidence. Only the matrix adapter decodes the Wasm CLI framing.
func matrixObservation(r runResult, script, quoted bool, prefixes []string) *implResult {
	raw := r.Out
	if script && r.Rc == 0 && !r.Timeout {
		if !strings.HasSuffix(raw, "bifrost.end\n") {
			return &implResult{Raw: raw, ProtocolError: "missing script completion marker", Rc: r.Rc}
		}
		r.Out = strings.TrimSuffix(raw, "bifrost.end\n")
	}
	if quoted && r.Rc == 0 {
		text := strings.TrimSuffix(r.Out, "\n")
		if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
			r.Out = text[1 : len(text)-1]
		}
	}
	result := resultFromInvocation(r, prefixes)
	result.Raw = raw
	return result
}

func resultFromInvocation(r runResult, extraPrefixes []string) *implResult {
	result := &implResult{
		Raw: r.Out, Norm: normalize(r.Out, extraPrefixes),
		Timeout: r.Timeout, Rc: r.Rc,
	}
	if r.Rc == 3 || hasCapabilitySkip(result.Norm) {
		result.Status = "SKIP"
	}
	return result
}

func adapterKernel(im Impl) string {
	if im.Cfg.Kernel != "" {
		return im.Cfg.Kernel
	}
	return "41.2"
}

func availableForCase(c aCase, available map[string]Impl) map[string]Impl {
	if len(c.Kernels) == 0 {
		return available
	}
	want := map[string]bool{}
	for _, k := range c.Kernels {
		want[k] = true
	}
	out := map[string]Impl{}
	for n, im := range available {
		if want[adapterKernel(im)] {
			out[n] = im
		}
	}
	return out
}

// evaluateCase runs a case across impls and decides the verdict.
func evaluateCase(c aCase, available map[string]Impl, s suite, programsDir string, heavyTimeout time.Duration) caseResult {
	available = availableForCase(c, available)
	results := map[string]*implResult{}
	if len(available) == 0 {
		return caseResult{PerImpl: results, Verdict: "PASS", Detail: "skipped: no matching kernels"}
	}
	for name, im := range available {
		results[name] = runCaseOnImpl(im, c, s, programsDir, heavyTimeout)
	}
	res := judgeCase(c, results)
	for _, name := range sortedKeys(results) {
		if reason := results[name].ProtocolError; reason != "" {
			results[name].Status = "FAIL"
			res.Verdict = "FAIL"
			res.Detail += fmt.Sprintf(" %s: %s", name, reason)
		}
	}
	return res
}

func setAll(m map[string]*implResult, status string) {
	for _, r := range m {
		r.Status = status
	}
}

func bucketDetail(norms map[string]string) string {
	buckets := map[string][]string{}
	for n, v := range norms {
		buckets[v] = append(buckets[v], n)
	}
	var parts []string
	for _, v := range sortedKeys2(buckets) {
		ns := buckets[v]
		sort.Strings(ns)
		parts = append(parts, fmt.Sprintf("%q <- %s", v, strings.Join(ns, ",")))
	}
	return strings.Join(parts, "; ")
}

func distinctValues(m map[string]string) map[string]bool {
	d := map[string]bool{}
	for _, v := range m {
		d[v] = true
	}
	return d
}

func sortedKeys(m map[string]*implResult) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func sortedKeys2(m map[string][]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// runHushDivergence drives the -q/*hush* file-write behaviour per impl.
func runHushDivergence(c aCase, available map[string]Impl) caseResult {
	results := map[string]*implResult{}
	tmpdir, err := os.MkdirTemp("", "bifrost_hush_")
	if err != nil {
		return caseResult{PerImpl: results, Verdict: "FAIL", Detail: err.Error()}
	}
	defer os.RemoveAll(tmpdir)
	buckets := map[string][]string{}
	for i, name := range sortedImpls(available) {
		im := available[name]
		outfile := filepath.Join(tmpdir, fmt.Sprintf("%d.out", i))
		prog := filepath.Join(tmpdir, fmt.Sprintf("%d_write.shen", i))
		source := fmt.Sprintf(`(let S (open %s out) (do (pr "hello" S) (close S)))`+"\n", shenLiteral(filepath.ToSlash(outfile)))
		if err := os.WriteFile(prog, []byte(source), 0o644); err != nil {
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: err.Error()}
		}
		r := runInvocation(buildHushArgv(name, im, prog), timeoutDefault, false, "")
		fi, err := os.Stat(outfile)
		if err != nil || !fi.Mode().IsRegular() || r.Timeout || r.Rc != 0 {
			results[name] = &implResult{Raw: r.Out, Status: "FAIL", Rc: r.Rc, Timeout: r.Timeout}
			return caseResult{PerImpl: results, Verdict: "FAIL", Detail: fmt.Sprintf("%s hush probe failed (exit %d, timeout %t, file error %v)", name, r.Rc, r.Timeout, err)}
		}
		observed := "empty"
		if fi.Size() > 0 {
			observed = "written"
		}
		results[name] = &implResult{Raw: fmt.Sprintf("%d bytes (%s)", fi.Size(), observed), Norm: observed}
		buckets[observed] = append(buckets[observed], name)
	}
	c.Expect = "hush"
	res := judgeCase(c, results)
	res.Detail = bucketJoin(buckets)
	if c.KnownDivergence != "" {
		res.Detail = "KNOWN DIVERGENCE [" + c.KnownDivergence + "]: " + res.Detail
	} else if res.Verdict == "FAIL" {
		res.Detail = "disagreement under -q/*hush* file write: " + res.Detail
	}
	return res
}

func buildHushArgv(name string, im Impl, prog string) []string {
	if name == "shen-lua" {
		return []string{im.Bin, "-q", prog}
	}
	return launcherArgv(im.Cfg, []string{im.Bin, "eval", "-q", "-l", prog})
}

func bucketJoin(buckets map[string][]string) string {
	var parts []string
	for _, b := range sortedKeys2(buckets) {
		ns := buckets[b]
		sort.Strings(ns)
		parts = append(parts, fmt.Sprintf("%s <- %s", b, strings.Join(ns, ",")))
	}
	return strings.Join(parts, "; ")
}
