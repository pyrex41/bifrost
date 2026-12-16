package main

import (
	"slices"
	"testing"
)

func TestMatrixPolicy(t *testing.T) {
	rows := []aCase{{Name: "a"}, {Name: "b", Heavy: true}, {Name: "a", Group: "repeat"}, {Name: "c"}}
	for _, tc := range []struct {
		heavy      bool
		only, want []string
	}{
		{false, nil, []string{"a", "a", "c"}}, {true, []string{"b", "a"}, []string{"a", "b", "a"}}, {false, []string{"b"}, nil},
	} {
		var got []string
		for _, c := range selectCases(rows, tc.heavy, tc.only) {
			got = append(got, c.Name)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("got %q expected %q", got, tc.want)
		}
	}
	failures, lines := renderMatrix(rows, map[string]caseResult{"a": {Verdict: "PASS"}, "b": {Verdict: "DIVERGE"}}, nil, nil)
	if failures != 1 || !slices.Contains(lines, "SUMMARY: 2 pass, 1 diverge (known), 1 FAIL  across 0 impls") || !slices.Contains(lines, "  ! c: ") || !slices.Contains(lines, "  * b: ") {
		t.Fatalf("missing verdict must fail: %d %q", failures, lines)
	}
}

func TestMatrixText(t *testing.T) {
	rows := []aCase{{Name: "a"}, {Name: "β"}}
	results := map[string]caseResult{
		"a": {Verdict: "PASS"},
		"β": {Verdict: "FAIL", PerImpl: map[string]*implResult{"shen-jit": {Status: "FAIL"}}, Detail: "reason"},
	}
	count, got := renderMatrix(rows, results, map[string]Impl{"shen-jit": {}}, map[string]string{"z": "missing"})
	want := []string{"", "==============================================================================", "BIFROST MATRIX  (impl x case)", "==============================================================================",
		"case  shen-jit  verdict", "-----------------------", "a     ----      PASS", "β    FAIL      FAIL", "-----------------------",
		"", "SKIPPED IMPLEMENTATIONS (launcher not found; reported, not failed):", "  - z: missing",
		"", "FAILURES:", "  ! β: reason", "", "SUMMARY: 1 pass, 0 diverge (known), 1 FAIL  across 1 impls", "=============================================================================="}
	if count != 1 || !slices.Equal(got, want) {
		t.Fatalf("matrix mismatch %q", got)
	}
}
