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
