package main

import (
	"reflect"
	"testing"
)

func TestJudgeParity(t *testing.T) {
	observations := []implResult{{Status: "SKIP"}, {Norm: "ok", Ok: true}, {Norm: "bad"}, {Timeout: true, Norm: "ok"}, {Norm: "\x00\"\nΩ"}}
	for _, expect := range []string{"output", "marker", "agreement", "version", "clean-exit", "divergence-table", "invalid"} {
		for _, known := range []string{"", "reason"} {
			for _, marker := range []string{"", "ok"} {
				c := aCase{Expect: expect, Golden: "ok", KnownDivergence: known, Table: map[string]string{"a": "ok", "b": "bad"}, Marker: marker, Contains: "43.7", Doc: "fixture"}
				for _, a := range observations {
					for _, b := range observations {
						inputs := func() map[string]*implResult { x, y := a, b; return map[string]*implResult{"a": &x, "b": &y} }
						want := oracleJudgeCase(c, inputs())
						got := judgeCase(c, inputs())
						if !reflect.DeepEqual(want, got) {
							t.Fatalf("%+v observations %+v %+v: want %+v got %+v", c, a, b, want, got)
						}
					}
				}
			}
		}
	}
}

func TestJudgeParityHush(t *testing.T) {
	for _, tc := range []struct{ why, other, want, detail string }{
		{"", "empty", "PASS", "empty <- a,b"},
		{"", "written", "FAIL", "disagreement under -q/*hush* file write: empty <- a; written <- b"},
		{"issue", "written", "DIVERGE", "KNOWN DIVERGENCE [issue]: empty <- a; written <- b"},
		{"issue", "empty", "FAIL", "KNOWN DIVERGENCE [issue]: empty <- a,b"},
	} {
		c := aCase{Expect: "hush", KnownDivergence: tc.why, Table: map[string]string{"a": "empty", "b": "written"}}
		got := judgeCase(c, map[string]*implResult{"a": {Norm: "empty"}, "b": {Norm: tc.other}})
		if got.Verdict != tc.want || got.Detail != tc.detail {
			t.Fatalf("%+v: got %+v", tc, got)
		}
	}
	c := aCase{Expect: "hush", KnownDivergence: "issue", Table: map[string]string{"a": "empty"}}
	got := judgeCase(c, map[string]*implResult{"a": {Norm: "empty"}, "b": {Norm: "written"}})
	if got.Verdict != "FAIL" || got.PerImpl["b"].Status != "FAIL" {
		t.Fatalf("unlisted hush port accepted: %+v", got)
	}
}
