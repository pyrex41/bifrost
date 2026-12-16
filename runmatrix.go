package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/pyrex41/shen-go/kl"
)

type caseFile struct {
	Group string  `json:"group"`
	Cases []aCase `json:"cases"`
}

func mustSub(efs fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(efs, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// casesFromDir reads *.json corpus files ({group, cases:[...]}) from a FS.
func casesFromDir(fsys fs.FS) ([]aCase, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []aCase
	for _, fn := range names {
		b, err := fs.ReadFile(fsys, fn)
		if err != nil {
			return nil, err
		}
		var blob caseFile
		if err := json.Unmarshal(b, &blob); err != nil {
			return nil, fmt.Errorf("%s: %w", fn, err)
		}
		group := blob.Group
		if group == "" {
			group = strings.TrimSuffix(fn, ".json")
		}
		for _, c := range blob.Cases {
			if c.Group == "" {
				c.Group = group
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// Keep full records in Go while Shen selects their indices.
func selectCases(raw []aCase, heavy bool, only []string) []aCase {
	rows := kl.Nil
	for i := len(raw) - 1; i >= 0; i-- {
		c := raw[i]
		rows = kl.Cons(listObjects([]kl.Obj{kl.MakeNumber(float64(i)), kl.MakeString(c.Name), controllerBool(c.Heavy)}), rows)
	}
	var selected []aCase
	for _, index := range kl.ListToSlice(shenCall("bf.select-cases", rows, controllerBool(heavy), shenStrings(only), kl.Nil)) {
		selected = append(selected, raw[int(kl.GetNumber(index))])
	}
	return selected
}

func executeCases(cases []aCase, available map[string]Impl, s suite, programsDir string, shake, qualify bool) map[string]caseResult {
	out := map[string]caseResult{}
	for _, c := range cases {
		fmt.Fprintf(os.Stderr, "running %-28s ... ", c.Name)
		t0 := time.Now()
		var res caseResult
		switch kl.GetSymbol(shenCall("bf.executor", kl.MakeString(c.Mode), kl.MakeString(c.Expect), controllerBool(shake))) {
		case "hush":
			res = runHushDivergence(c, available)
		case "parity":
			res = runYggdrasilParity(c, available, qualify)
		case "shake":
			res = runShakeCase(c, available, s, programsDir)
		default:
			res = evaluateCase(c, available, s, programsDir, timeoutHeavy)
		}
		if qualify {
			names := sortedKeys(available)
			// A golden value can be printed before a crash. Preserve the
			// normal matrix's historical treatment of negative examples.
			for _, name := range names {
				r := res.PerImpl[name]
				if r == nil || r.Status == "SKIP" {
					continue
				}
				issue := kl.GetString(shenCall("bf.process-error", kl.MakeNumber(float64(r.Rc)), controllerBool(r.Timeout), controllerBool(r.Truncated)))
				if issue != "" {
					r.Status = "FAIL"
					res.Verdict = "FAIL"
					res.Detail += fmt.Sprintf(" %s: %s", name, issue)
				}
			}
			statuses := resultCells(res, names)
			row := stringList(shenCall("bf.coverage-verdict", kl.MakeString(res.Verdict), shenStrings(statuses), kl.MakeString(res.Detail)))
			res.Verdict, res.Detail = row[0], row[1]
		}
		out[c.Name] = res
		fmt.Fprintf(os.Stderr, "%s (%.1fs)\n", res.Verdict, time.Since(t0).Seconds())
	}
	return out
}

func skipNote(available map[string]Impl, detail string) caseResult {
	results := map[string]*implResult{}
	for n := range available {
		results[n] = &implResult{Status: "SKIP"}
	}
	return caseResult{PerImpl: results, Verdict: "PASS", Detail: "SKIPPED: " + detail}
}

func textWidth(s string) kl.Obj { return kl.MakeNumber(float64(len(s))) }

func resultCells(result caseResult, names []string) []string {
	cells := make([]string, len(names))
	for i, n := range names {
		if r := result.PerImpl[n]; r != nil {
			cells[i] = r.Status
		}
	}
	return cells
}

func renderMatrix(cases []aCase, results map[string]caseResult, available map[string]Impl, skipped map[string]string) (int, []string) {
	var names []string
	var ports, rows, missing []kl.Obj
	for _, name := range implOrder {
		if _, ok := available[name]; ok {
			names = append(names, name)
			ports = append(ports, listObjects([]kl.Obj{kl.MakeString(name), textWidth(name)}))
		}
	}
	for _, c := range cases {
		result := results[c.Name]
		cells := resultCells(result, names)
		rows = append(rows, listObjects([]kl.Obj{kl.MakeString(c.Name), textWidth(c.Name), kl.MakeString(result.Verdict), shenStrings(cells), kl.MakeString(result.Detail)}))
	}
	for _, name := range sortedKeys(skipped) {
		missing = append(missing, shenStrings([]string{name, skipped[name]}))
	}
	table := kl.ListToSlice(shenCall("bf.table", listObjects(ports), listObjects(rows), listObjects(missing)))
	return int(kl.GetNumber(table[0])), stringList(table[1])
}

func printMatrix(cases []aCase, results map[string]caseResult, available map[string]Impl, skipped map[string]string) int {
	failures, lines := renderMatrix(cases, results, available, skipped)
	fmt.Println(strings.Join(lines, "\n"))
	return failures
}

// runMatrix is the default (no-subcommand) path: the differential test matrix.
func runMatrix(args []string) int {
	fs := newFlagSet("bifrost")
	qualify := fs.Bool("qualify", false, "require every selected port to participate in every case")
	heavy := fs.Bool("heavy", false, "include heavy (yggdrasil) cases")
	only := fs.String("only", "", "run only these cases (comma-separated)")
	implsFlag := fs.String("impls", "", "comma-separated subset of impls to drive")
	list := fs.Bool("list", false, "list impls + cases and exit")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	suitePath := fs.String("suite", "", "run a project's bifrost.suite.json instead of the corpus")
	shake := fs.Bool("shake", false, "diff standalone artifacts per target (deploy-path parity)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	s := defaultSuite()
	if *suitePath != "" {
		var err error
		s, err = buildSuiteFromManifest(*suitePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "bifrost:", err)
			return 2
		}
	}
	if *suitePath != "" {
		if s.AdaptersPath != "" {
			os.Setenv("BIFROST_ADAPTERS", s.AdaptersPath)
		}
	}
	a, err := loadAdapters()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost:", err)
		return 2
	}
	var requested []string
	var restrict map[string]bool
	if *implsFlag != "" {
		restrict = map[string]bool{}
		for _, n := range strings.Split(*implsFlag, ",") {
			name := strings.TrimSpace(n)
			requested = append(requested, name)
			restrict[name] = true
		}
	}
	available, skipped := a.discover(restrict)

	var selected []string
	if *only != "" {
		for _, name := range strings.Split(*only, ",") {
			selected = append(selected, strings.TrimSpace(name))
		}
	}
	cases, err := s.loadCases(*heavy, selected)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost:", err)
		return 2
	}
	if *qualify {
		if *list || fs.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "bifrost: qualification requires a matrix run without positional arguments")
			return 2
		}
		var names []string
		for _, c := range cases {
			names = append(names, c.Name)
		}
		problem := kl.GetString(shenCall("bf.coverage", shenStrings(sortedKeys(available)), shenStrings(requested), shenStrings(selected), shenStrings(names)))
		if problem == "" {
			problem = checkHosts(available)
		}
		if problem != "" {
			fmt.Fprintln(os.Stderr, "bifrost:", problem)
			return 2
		}
	}
	if *list {
		if *suitePath != "" {
			fmt.Printf("Suite: %s  (root %s)\n\n", s.Name, s.Root)
		}
		var ports, rows []kl.Obj
		addPort := func(n, path string, ok bool) {
			ports = append(ports, listObjects([]kl.Obj{kl.MakeString(n), textWidth(n), kl.MakeString(path), controllerBool(ok)}))
		}
		for _, n := range a.names() {
			if im, ok := available[n]; ok {
				addPort(n, im.Bin, true)
			}
		}
		for _, n := range sortedKeys(skipped) {
			addPort(n, skipped[n], false)
		}
		for _, c := range cases {
			rows = append(rows, listObjects([]kl.Obj{kl.MakeString(c.Name), textWidth(c.Name), kl.MakeString(c.Mode), textWidth(c.Mode), kl.MakeString(c.Expect), controllerBool(c.Heavy)}))
		}
		fmt.Println(strings.Join(stringList(shenCall("bf.listing", listObjects(ports), listObjects(rows))), "\n"))
		return 0
	}

	if len(available) == 0 {
		fmt.Println("ERROR: no implementations available. Set env overrides or build them.")
		for _, n := range sortedKeys(skipped) {
			fmt.Printf("  - %s: %s\n", n, skipped[n])
		}
		return 2
	}

	cleanup, err := s.preparePrograms()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost:", err)
		return 2
	}
	defer cleanup()
	results := executeCases(cases, available, s, s.ProgramsDir, *shake, *qualify)

	if *jsonOut {
		printJSON(available, skipped, results)
	}
	nfail := printMatrix(cases, results, available, skipped)
	if nfail > 0 {
		return 1
	}
	return 0
}

func printJSON(available map[string]Impl, skipped map[string]string, results map[string]caseResult) {
	type implJSON struct {
		Status string `json:"status"`
		Norm   string `json:"norm"`
	}
	type caseJSON struct {
		Verdict string              `json:"verdict"`
		Detail  string              `json:"detail"`
		Impls   map[string]implJSON `json:"impls"`
	}
	blob := map[string]any{}
	var avail []string
	for _, n := range implOrder {
		if _, ok := available[n]; ok {
			avail = append(avail, n)
		}
	}
	blob["available"] = avail
	blob["skipped"] = skipped
	cj := map[string]caseJSON{}
	for name, r := range results {
		impls := map[string]implJSON{}
		for i, pr := range r.PerImpl {
			impls[i] = implJSON{Status: pr.Status, Norm: pr.Norm}
		}
		cj[name] = caseJSON{Verdict: r.Verdict, Detail: r.Detail, Impls: impls}
	}
	blob["cases"] = cj
	b, _ := json.MarshalIndent(blob, "", "  ")
	fmt.Println(string(b))
}
