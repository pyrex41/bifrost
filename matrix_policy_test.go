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
	pass, div, fail := matrixSummary(rows, map[string]caseResult{"a": {Verdict: "PASS"}, "b": {Verdict: "DIVERGE"}})
	if pass != 2 || !slices.Equal(div, []string{"b"}) || !slices.Equal(fail, []string{"c"}) {
		t.Fatalf("missing verdict must fail: %d %q %q", pass, div, fail)
	}
}
