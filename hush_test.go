package main

import "testing"

func TestHushMissingPortCannotMatchEmptyBucket(t *testing.T) {
	c := aCase{KnownDivergence: "hush", Table: map[string]string{"absent": "empty"}}
	result := runHushDivergence(c, map[string]Impl{"absent": {Bin: "missing-bifrost-impl-123"}})
	if result.Verdict != "FAIL" || result.PerImpl["absent"].Status != "FAIL" {
		t.Fatalf("missing port passed: %+v", result)
	}
}

func TestHushRequiresDocumentedBucket(t *testing.T) {
	for _, row := range []struct{ want, verdict string }{{"empty", "DIVERGE"}, {"written", "FAIL"}, {"", "FAIL"}} {
		c := aCase{Expect: "hush", KnownDivergence: "hush", Table: map[string]string{}}
		if row.want != "" {
			c.Table["p"] = row.want
		}
		r := judgeCase(c, map[string]*implResult{"p": {Norm: "empty"}})
		if r.Verdict != row.verdict {
			t.Fatalf("pin %q got %v", row.want, r)
		}
	}
}
