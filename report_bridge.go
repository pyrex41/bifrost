package main

import "github.com/pyrex41/shen-go/kl"

// shenReportStats keeps summary policy in the Shen controller while preserving
// the Go report's JSON and Markdown schemas. The host supplies only numbers.
func shenReportStats(xs []float64) (median, lo, hi float64) {
	items := make([]kl.Obj, len(xs))
	for i, x := range xs {
		items[i] = kl.MakeNumber(x)
	}
	result := shenCall("bf.report.stats", listObjects(items))
	values := kl.ListToSlice(result)
	if len(values) != 3 {
		panic("Shen controller: bf.report.stats returned malformed result")
	}
	return kl.GetNumber(values[0]), kl.GetNumber(values[1]), kl.GetNumber(values[2])
}
