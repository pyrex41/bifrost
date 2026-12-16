package main

import (
	"fmt"
	"strings"

	"github.com/pyrex41/shen-go/kl"
)

// The Shen judge chooses the policy and every status. Keep byte quoting and
// the public diagnostic layout here alongside the Go JSON/text renderers.
func judgeCase(c aCase, results map[string]*implResult) caseResult {
	var names []string
	var records []kl.Obj
	norms := map[string]string{}
	known := c.KnownDivergence != ""
	var moved []string
	for _, n := range sortedKeys(results) {
		r := results[n]
		if r.Status == "SKIP" {
			continue
		}
		names = append(names, n)
		norms[n] = r.Norm
		want, pinned := c.Table[n]
		changed := known && ((pinned && want != r.Norm) || (!pinned && c.Expect == "hush"))
		if changed {
			moved = append(moved, n)
		}
		records = append(records, listObjects([]kl.Obj{kl.MakeString(r.Norm), controllerBool(r.Timeout), controllerBool(r.Ok), controllerBool(strings.Contains(r.Norm, c.Marker)), controllerBool(changed)}))
	}
	answer := kl.ListToSlice(shenCall("bf.judge", kl.MakeString(c.Expect), kl.MakeString(c.Golden), controllerBool(known), listObjects(records)))
	if len(answer) != 3 {
		panic("malformed Shen verdict")
	}
	cells := kl.ListToSlice(answer[2])
	if len(cells) != len(names) {
		panic("missing Shen observations")
	}
	res := caseResult{PerImpl: results, Verdict: kl.GetString(answer[0])}
	var failed []string
	for i, n := range names {
		status := kl.GetString(cells[i])
		switch status {
		case "FAIL":
			failed = append(failed, n)
		case "PASS", "DIVERGE":
		default:
			panic("invalid Shen status")
		}
		results[n].Status = status
	}
	mode := kl.GetSymbol(answer[1])
	if mode == "skipped" {
		res.Detail = "SKIPPED: every implementation reported an unavailable capability (exit 3)"
		return res
	}
	if res.Verdict == "PASS" {
		return res
	}
	switch mode {
	case "timeout":
		res.Detail = "timeout on: " + strings.Join(failed, ", ")
	case "marker":
		res.Detail = fmt.Sprintf("marker %q missing on: %s", c.Marker, strings.Join(failed, ", "))
	case "golden":
		for i, n := range failed {
			failed[i] = fmt.Sprintf("%s=%q", n, norms[n])
		}
		res.Detail = fmt.Sprintf("golden=%q; mismatches: %s", c.Golden, strings.Join(failed, ", "))
	case "agree":
		if !strings.Contains(norms[names[0]], c.Marker) {
			res.Detail = fmt.Sprintf("ports AGREE but marker %q absent (suite did not report success on any port)", c.Marker)
		}
		for _, n := range moved {
			res.Detail += fmt.Sprintf("%s=%q left documented bucket %q; ", n, norms[n], c.Table[n])
		}
	case "pinned":
		for i, n := range moved {
			moved[i] = fmt.Sprintf("%s=%q (table %q)", n, norms[n], c.Table[n])
		}
		if len(moved) > 0 {
			res.Detail = "left documented bucket: " + strings.Join(moved, ", ") + "; "
		}
		res.Detail += fmt.Sprintf("KNOWN DIVERGENCE [%s]: %s", c.KnownDivergence, bucketDetail(norms))
	case "mismatch":
		res.Detail = bucketDetail(norms)
	case "version":
		res.Detail = fmt.Sprintf("version must contain %q", c.Contains)
	case "clean":
		res.Detail = "REPL did not exit cleanly on EOF (hang/timeout)"
	case "documented":
		res.Detail = c.Doc
	case "unknown":
		res.Detail = "unknown expect " + c.Expect
	default:
		panic("unknown Shen diagnosis")
	}
	return res
}
