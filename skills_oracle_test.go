package main

import (
	"fmt"
	"reflect"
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
		for _, out := range []string{"", markOK, markAccepted, markRejected, markRejected + " type error in foo\r\nignored", markRejected + " wrong\ntype error"} {
			pass, why := judgeCheck(mode, out)
			if p, w := originalJudgeCheck(mode, out); p != pass || w != why {
				t.Fatalf("%q %q: %v %q want %v %q", mode, out, pass, why, p, w)
			}
		}
	}
}

// extractShenBlocks returns the shen blocks of one Markdown file, in order.
func originalExtractShenBlocks(file, text string) ([]shenBlock, error) {
	var blocks []shenBlock
	lines := strings.Split(text, "\n")
	prev := ""
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		if fence, info, ok := openingFence(trimmed); ok {
			start := i + 1
			var body []string
			closed := false
			for i++; i < len(lines); i++ {
				l := strings.TrimRight(lines[i], "\r")
				if strings.HasPrefix(strings.TrimSpace(l), fence) && strings.Trim(strings.TrimSpace(l), string(fence[0])) == "" {
					closed = true
					break
				}
				body = append(body, l)
			}
			if !closed {
				return nil, fmt.Errorf("%s:%d: unclosed code fence", file, start)
			}
			if info == "shen" {
				b := shenBlock{File: file, Line: start, Mode: "accept", Code: strings.Join(body, "\n") + "\n"}
				switch prev {
				case "<!-- reject -->":
					b.Mode = "reject"
				case "<!-- skip -->":
					b.Mode = "skip"
				case "<!-- fresh -->":
					b.Fresh = true
				case "<!-- untyped -->":
					b.Untyped = true
				}
				blocks = append(blocks, b)
			}
			prev = ""
			continue
		}
		if trimmed != "" {
			prev = trimmed
		}
	}
	return blocks, nil
}

// openingFence recognises ``` or ~~~ fences and returns the fence and the first
// word of its info string.
func openingFence(line string) (string, string, bool) {
	for _, c := range []string{"`", "~"} {
		if strings.HasPrefix(line, c+c+c) {
			n := 0
			for n < len(line) && string(line[n]) == c {
				n++
			}
			info := strings.Fields(line[n:])
			word := ""
			if len(info) > 0 {
				word = strings.ToLower(info[0])
			}
			return line[:n], word, true
		}
	}
	return "", "", false
}

func extractShenBlocks(file, text string) ([]shenBlock, error) {
	blocks, err := markdownBlocks(file, text)
	if err != nil {
		return nil, err
	}
	return decodeBlocks(file, blocks), nil
}

func TestSkillMarkdownOracle(t *testing.T) {
	for _, fence := range []string{"~~~", "~~~~", "```", "`````"} {
		for _, tag := range []string{"shen", " SHEN example", "ShEn", "shen-x", "go", ""} {
			for _, end := range []string{fence, fence + fence, "~", "", fence + " other"} {
				input := "intro\n<!-- reject -->\r\n\n  " + fence + tag + "\n  A\r\nB\n" + end + "\n"
				want, oldErr := originalExtractShenBlocks("x", input)
				got, err := extractShenBlocks("x", input)
				if !reflect.DeepEqual(got, want) || fmt.Sprint(oldErr) != fmt.Sprint(err) {
					t.Fatalf("%q got %#v %v want %#v %v", input, got, err, want, oldErr)
				}
			}
		}
	}
}

const (
	markOK       = "BIFROST-SKILL-OK"
	markAccepted = "BIFROST-SKILL-ACCEPTED"
	markRejected = "BIFROST-SKILL-REJECTED"
)

func judgeCheck(mode, out string) (bool, string) {
	why := skillResult(mode, runResult{Out: out})
	return why == "", why
}

func TestSkillRequiresConsistentCompleteEvidence(t *testing.T) {
	for _, r := range []runResult{{Out: "echo " + markOK}, {Out: markOK + "\n" + markAccepted}, {Out: markOK, Rc: 7}, {Out: markOK, Timeout: true}, {Out: markOK, Truncated: true}} {
		if skillResult("accept", r) == "" {
			t.Errorf("accepted %+v", r)
		}
	}
	if skillResult("reject", runResult{Out: markAccepted + markRejected + " type error"}) == "" {
		t.Fatal("accepted concatenated records")
	}
}
