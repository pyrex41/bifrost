package main

import (
	"fmt"
	"sort"
	"strings"
)

// Frozen from cc1a376 for independent policy comparisons.
// oracleJudgeCase decides a case's verdict from its per-impl results.
func oracleJudgeCase(c aCase, results map[string]*implResult) caseResult {
	res := caseResult{PerImpl: results, Verdict: "PASS"}
	active := map[string]*implResult{}
	for name, result := range results {
		if result.Status != "SKIP" {
			active[name] = result
		}
	}
	if len(active) == 0 {
		res.Detail = "SKIPPED: every implementation reported an unavailable capability (exit 3)"
		return res
	}

	markerCheck := func() (bool, []string) {
		var missing []string
		for n, r := range active {
			if r.Timeout || (c.Marker != "" && !strings.Contains(r.Norm, c.Marker)) {
				missing = append(missing, n)
			}
		}
		sort.Strings(missing)
		return len(missing) == 0, missing
	}

	switch c.Expect {
	case "marker":
		ok, missing := markerCheck()
		for n, r := range active {
			if contains(missing, n) {
				r.Status = "FAIL"
			} else {
				r.Status = "PASS"
			}
		}
		if !ok {
			res.Verdict = "FAIL"
			res.Detail = fmt.Sprintf("marker %q missing on: %s", c.Marker, strings.Join(missing, ", "))
		}
	case "output":
		for _, r := range active {
			if r.Timeout {
				r.Status = "FAIL"
				res.Verdict = "FAIL"
			} else if r.Norm == c.Golden {
				r.Status = "PASS"
			} else {
				r.Status = "FAIL"
				res.Verdict = "FAIL"
			}
		}
		if res.Verdict == "FAIL" {
			var parts []string
			for _, n := range sortedKeys(active) {
				if active[n].Status == "FAIL" {
					parts = append(parts, fmt.Sprintf("%s=%q", n, active[n].Norm))
				}
			}
			res.Detail = fmt.Sprintf("golden=%q; mismatches: %s", c.Golden, strings.Join(parts, ", "))
		}
	case "agreement":
		var timed []string
		norms := map[string]string{}
		for _, n := range sortedKeys(active) {
			norms[n] = active[n].Norm
			if active[n].Timeout {
				timed = append(timed, n)
			}
		}
		distinct := distinctValues(norms)
		isDiv := c.KnownDivergence != ""
		switch {
		case len(timed) > 0:
			res.Verdict = "FAIL"
			for _, r := range active {
				if r.Timeout {
					r.Status = "FAIL"
				} else {
					r.Status = "PASS"
				}
			}
			res.Detail = "timeout on: " + strings.Join(timed, ", ")
		case len(distinct) <= 1:
			if c.Marker != "" {
				ok, _ := markerCheck()
				if ok {
					setAll(active, "PASS")
				} else {
					setAll(active, "FAIL")
					res.Verdict = "FAIL"
					res.Detail = fmt.Sprintf("ports AGREE but marker %q absent (suite did not report success on any port)", c.Marker)
				}
			} else {
				setAll(active, "PASS")
			}
			if isDiv {
				// Only one bucket among the ports that ran: still pin each
				// listed port to its documented bucket.
				for _, n := range sortedKeys(active) {
					if want, ok := c.Table[n]; ok && active[n].Norm != want {
						active[n].Status = "FAIL"
						res.Verdict = "FAIL"
						res.Detail += fmt.Sprintf("%s=%q left documented bucket %q; ", n, active[n].Norm, want)
					}
				}
			}
		default:
			if isDiv {
				res.Verdict = "DIVERGE"
				setAll(active, "DIVERGE")
				// A table pins each listed port to its documented bucket, so
				// a port that moves bucket is a real FAIL, not more noise.
				var moved []string
				for _, n := range sortedKeys(active) {
					if want, ok := c.Table[n]; ok && active[n].Norm != want {
						active[n].Status = "FAIL"
						moved = append(moved, fmt.Sprintf("%s=%q (table %q)", n, active[n].Norm, want))
					}
				}
				if len(moved) > 0 {
					res.Verdict = "FAIL"
					res.Detail = "left documented bucket: " + strings.Join(moved, ", ") + "; "
				}
			} else {
				res.Verdict = "FAIL"
				setAll(active, "FAIL")
			}
			buckets := bucketDetail(norms)
			if isDiv {
				res.Detail += fmt.Sprintf("KNOWN DIVERGENCE [%s]: %s", c.KnownDivergence, buckets)
			} else {
				res.Detail = buckets
			}
		}
	case "version":
		for _, r := range active {
			if r.Ok {
				r.Status = "PASS"
			} else {
				r.Status = "FAIL"
				res.Verdict = "FAIL"
			}
		}
		if res.Verdict == "FAIL" {
			res.Detail = fmt.Sprintf("version must contain %q", c.Contains)
		}
	case "clean-exit":
		for _, r := range active {
			if r.Ok {
				r.Status = "PASS"
			} else {
				r.Status = "FAIL"
				res.Verdict = "FAIL"
			}
		}
		if res.Verdict == "FAIL" {
			res.Detail = "REPL did not exit cleanly on EOF (hang/timeout)"
		}
	case "divergence-table":
		res.Verdict = "DIVERGE"
		res.Detail = c.Doc
		setAll(active, "DIVERGE")
	default:
		res.Verdict = "FAIL"
		res.Detail = "unknown expect " + c.Expect
		setAll(active, "FAIL")
	}
	return res
}

func contains(ss []string, x string) bool {
	for _, s := range ss {
		if s == x {
			return true
		}
	}
	return false
}

func distinctValues(m map[string]string) map[string]bool {
	d := map[string]bool{}
	for _, v := range m {
		d[v] = true
	}
	return d
}
