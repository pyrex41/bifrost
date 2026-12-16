package main

import "testing"

// Expected strings come from the Go reporter. Strict comparisons also
// reject zero targets and singletons even when the command succeeded.
func TestDeploymentReport(t *testing.T) {
	const tooFew = "fewer than two buildable targets"
	for _, tc := range []struct {
		a, b, verdict, detail, first, second string
	}{
		{"SKIP", "SKIP", "FAIL", tooFew, "SKIP", "SKIP"},
		{"PASS", "SKIP", "FAIL", tooFew, "FAIL", "SKIP"},
		{"FAIL", "PASS", "FAIL", "artifact build/run failed: a(timeout)", "FAIL", "PASS"},
		{"FAIL", "FAIL", "FAIL", "artifact build/run failed: a(timeout), b(timeout)", "FAIL", "FAIL"},
		{"PASS", "PASS", "PASS", "shaken artifacts BYTE-IDENTICAL across 2 targets (a, b)", "PASS", "PASS"},
	} {
		results := map[string]*implResult{"b": {Status: tc.b}, "a": {Status: tc.a}, "c": {Status: "SKIP"}}
		for _, r := range results {
			r.Norm = "ok"
			if r.Status == "FAIL" {
				r.Norm = "timeout"
			}
		}
		got := deployVerdict(results, "ok")
		if got.Verdict != tc.verdict || got.Detail != tc.detail || results["a"].Status != tc.first || results["b"].Status != tc.second || results["c"].Status != "SKIP" {
			t.Fatalf("%+v: %+v, %+v", tc, got, results)
		}
	}
	for _, tc := range []struct{ value, want string }{
		{"a", "shaken artifacts DISAGREE: \"a\" <- b; \"z\" <- a"},
		{"z", `shaken artifacts agree but marker "a\nb" absent`},
	} {
		results := map[string]*implResult{"a": {Norm: "z", Status: "PASS"}, "b": {Norm: tc.value, Status: "PASS"}}
		got := deployVerdict(results, "a\nb")
		if got.Verdict != "FAIL" || got.Detail != tc.want || results["a"].Status != "FAIL" || results["b"].Status != "FAIL" {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}

func TestDeploymentFailedWithMarker(t *testing.T) {
	results := map[string]*implResult{"a": {Status: "FAIL", Norm: "ok before error"}, "b": {Status: "PASS", Norm: "ok"}}
	got := deployVerdict(results, "ok")
	if got.Verdict != "FAIL" || results["a"].Status != "FAIL" || results["b"].Status != "PASS" || got.Detail != "artifact build/run failed: a(ok before error)" {
		t.Fatalf("marker masked process result: %+v, a=%+v b=%+v", got, results["a"], results["b"])
	}
}
