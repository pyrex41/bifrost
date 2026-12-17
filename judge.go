package main

import (
	"strconv"
	"strings"

	"github.com/pyrex41/shen-go/kl"
)

// Marshal observations in stable order. The controller owns table membership,
// verdicts and diagnostics. Go quotes arbitrary child bytes for display.
func judgeCase(c aCase, results map[string]*implResult) caseResult {
	var names []string
	var records []kl.Obj
	for _, n := range sortedKeys(results) {
		r := results[n]
		if r.Status == "SKIP" {
			continue
		}
		names = append(names, n)
		want := kl.Nil
		if value, ok := c.Table[n]; ok {
			want = kl.MakeString(value)
		}
		records = append(records, listObjects([]kl.Obj{kl.MakeString(r.Norm), controllerBool(r.Timeout), controllerBool(r.Ok), controllerBool(strings.Contains(r.Norm, c.Marker)), want}))
	}
	rows := listObjects(records)
	answer := shenCall("bf.judge", kl.MakeString(c.Expect), kl.MakeString(c.Golden), controllerBool(c.KnownDivergence != ""), rows)
	fields := kl.ListToSlice(answer)
	if len(fields) != 3 {
		panic("malformed Shen verdict")
	}
	cells := stringList(fields[2])
	if len(cells) != len(names) {
		panic("missing Shen observations")
	}
	res := caseResult{PerImpl: results, Verdict: kl.GetString(fields[0])}
	for i, n := range names {
		switch cells[i] {
		case "PASS", "DIVERGE", "FAIL":
			results[n].Status = cells[i]
		default:
			panic("invalid Shen status")
		}
	}
	if res.Verdict == "PASS" && len(names) > 0 && c.Expect != "hush" {
		return res
	}
	var labels []kl.Obj
	norms := map[string]string{}
	for _, n := range names {
		norms[n] = results[n].Norm
		labels = append(labels, shenStrings([]string{n, strconv.Quote(norms[n]), strconv.Quote(c.Table[n])}))
	}
	info := shenStrings([]string{c.Expect, c.KnownDivergence, strconv.Quote(c.Marker), strconv.Quote(c.Golden), strconv.Quote(c.Contains), c.Doc})
	res.Detail = kl.GetString(shenCall("bf.diagnose", answer, info, rows, listObjects(labels), kl.MakeString(formatBuckets(norms, c.Expect != "hush"))))
	return res
}
