package main

import (
	"fmt"
	"strings"
	"testing"
)

// Preserve the pre-migration port protocol as an independent test oracle.
func originalCheckExpr(blocks []shenBlock, files []string) string {
	q := func(f string) string { return `"` + strings.ReplaceAll(f, `\`, `/`) + `"` }
	load := func(bl shenBlock, f string) string {
		if bl.Untyped {
			return "(do (tc -) (load " + q(f) + ") (tc +))"
		}
		return "(load " + q(f) + ")"
	}
	var b strings.Builder
	b.WriteString("(do (tc +) ")
	n := len(blocks) - 1
	for i := 0; i < n; i++ {
		b.WriteString(load(blocks[i], files[i]) + " ")
	}
	if blocks[n].Mode == "reject" {
		fmt.Fprintf(&b, `(trap-error (do %s (output "~%%%s~%%")) (/. E (output "~%%%s ~A~%%" (error-to-string E)))))`, load(blocks[n], files[n]), markAccepted, markRejected)
	} else {
		fmt.Fprintf(&b, `%s (output "~%%%s~%%"))`, load(blocks[n], files[n]), markOK)
	}
	return b.String()
}

// judgeCheck reads a port's output for one program.
func originalJudgeCheck(mode, out string) (bool, string) {
	if mode == "reject" {
		i := strings.Index(out, markRejected)
		if i < 0 {
			if strings.Contains(out, markAccepted) {
				return false, "accepted, but the block is marked <!-- reject -->"
			}
			return false, "an earlier block of the file did not load"
		}
		why := strings.TrimSpace(firstLine(out[i+len(markRejected):]))
		if !strings.Contains(why, "type error") {
			return false, "failed, but not with a type error: " + why
		}
		return true, ""
	}
	if !strings.Contains(out, markOK) {
		return false, "did not load under (tc +)"
	}
	return true, ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func TestSkillProtocolParity(t *testing.T) {
	for _, mode := range []string{"accept", "reject"} {
		for _, u := range []bool{false, true} {
			for _, n := range []int{1, 2, 8} {
				var blocks []shenBlock
				var paths []string
				for i := 0; i < n; i++ {
					blocks = append(blocks, shenBlock{Mode: mode, Untyped: (i%2 == 0) == u})
					paths = append(paths, fmt.Sprintf("C:\\space dir\\file%d.shen", i))
				}
				if got, want := checkExpr(blocks, paths), originalCheckExpr(blocks, paths); got != want {
					t.Fatalf("got %q want %q", got, want)
				}
			}
		}
		for _, out := range []string{"", markOK, markAccepted, markRejected, markRejected + " type error in foo\r\nignored", markAccepted + markRejected + " wrong\ntype error"} {
			pass, why := judgeCheck(mode, out)
			if p, w := originalJudgeCheck(mode, out); p != pass || w != why {
				t.Fatalf("%q %q: %v %q want %v %q", mode, out, pass, why, p, w)
			}
		}
	}
}
