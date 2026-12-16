package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pyrex41/shen-go/kl"
)

// A skill's Shen examples are checked, not trusted. Every fenced block tagged
// `shen` in a skill's Markdown is typechecked under (tc +) on a real port. The
// blocks of one file accumulate, like a literate program, so a later block may
// use an earlier one's datatypes and functions. Each block is loaded as a file
// of its own, after the earlier ones: a datatype is compiled when its file is
// read, so a side condition may only call functions loaded before it. An HTML
// comment on the line
// before the fence changes what is expected of the block:
//
//	<!-- reject -->  the checker must refuse it with a type error; it is not
//	                 kept for later blocks
//	<!-- skip -->    not checked (a fragment, or another language's syntax)
//	<!-- fresh -->   checked, but starts the accumulation again
//	<!-- untyped --> loaded under (tc -), as defprolog and code without
//	                 signatures must be; later blocks are typechecked again
type shenBlock struct {
	File    string // path of the Markdown file within the skills tree
	Line    int    // line of the opening fence
	Mode    string // "accept", "reject" or "skip"
	Fresh   bool
	Untyped bool
	Code    string
}

func markdownBlocks(file, text string) (kl.Obj, error) {
	lines := strings.Split(text, "\n")
	rows := make([]kl.Obj, len(lines))
	for i, line := range lines {
		raw := strings.TrimRight(line, "\r")
		rows[i] = shenStrings([]string{raw, strings.TrimSpace(raw)})
	}
	result := kl.ListToSlice(shenCall("bf.blocks", listObjects(rows)))
	if line := int(kl.GetNumber(result[0])); line != 0 {
		return kl.Nil, fmt.Errorf("%s:%d: unclosed code fence", file, line)
	}
	return result[1], nil
}

func decodeBlocks(file string, forms kl.Obj) []shenBlock {
	var blocks []shenBlock
	for _, v := range kl.ListToSlice(forms) {
		fields := kl.ListToSlice(v)
		blocks = append(blocks, shenBlock{file, int(kl.GetNumber(fields[0])), kl.GetString(fields[1]), fields[2] == kl.True, fields[3] == kl.True, kl.GetString(fields[4])})
	}
	return blocks
}

// shenProgram is one check: the block, and the earlier accepted blocks of its
// file, which are loaded first.
type shenProgram struct {
	Block  shenBlock
	Before []shenBlock
}

// skillPrograms turns the blocks of every Markdown file of the named skills
// into programs to check.
func skillPrograms(fsys fs.FS, names []string) ([]shenProgram, error) {
	var progs []shenProgram
	for _, n := range names {
		var files []string
		err := fs.WalkDir(fsys, n, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(files)
		for _, f := range files {
			b, err := fs.ReadFile(fsys, f)
			if err != nil {
				return nil, err
			}
			blocks, err := markdownBlocks(f, string(b))
			if err != nil {
				return nil, err
			}
			for _, row := range kl.ListToSlice(shenCall("bf.programs", blocks, kl.Nil)) {
				steps := decodeBlocks(f, row)
				last := len(steps) - 1
				progs = append(progs, shenProgram{steps[last], steps[:last]})
			}
		}
	}
	return progs, nil
}

const (
	markOK       = "BIFROST-SKILL-OK"
	markAccepted = "BIFROST-SKILL-ACCEPTED"
	markRejected = "BIFROST-SKILL-REJECTED"
)

// checkExpr is the expression a port evaluates to check one program: load the
// earlier files under (tc +), then the block's own file.
// files[i] holds blocks[i]; the last is the block under check.
func checkExpr(blocks []shenBlock, files []string) string {
	rows := make([]kl.Obj, len(blocks))
	for i, b := range blocks {
		rows[i] = listObjects([]kl.Obj{kl.MakeString(strings.ReplaceAll(files[i], `\`, "/")), controllerBool(b.Untyped)})
	}
	return kl.GetString(shenCall("bf.skill-check", listObjects(rows), kl.MakeString(blocks[len(blocks)-1].Mode)))
}

func judgeCheck(mode, out string) (bool, string) {
	_, tail, rejected := strings.Cut(out, markRejected)
	line, _, _ := strings.Cut(tail, "\n")
	why := strings.TrimSpace(line)
	reason := kl.GetString(shenCall("bf.skill-verdict", kl.MakeString(mode),
		controllerBool(strings.Contains(out, markOK)), controllerBool(strings.Contains(out, markAccepted)),
		controllerBool(rejected), controllerBool(strings.Contains(why, "type error")), kl.MakeString(why)))
	return reason == "", reason
}

func cmdSkillsCheck(rest []string) int {
	fsx := newFlagSet("bifrost skills check")
	impl := fsx.String("impl", "", "port to use (overrides pin/default)")
	dir := fsx.String("dir", "", "check the skills in this directory instead of the embedded ones")
	verbose := fsx.Bool("v", false, "print each port's output")
	if err := fsx.Parse(reorderArgs(rest, "impl", "dir")); err != nil {
		return 2
	}
	fsys := skillsRoot()
	if *dir != "" {
		fsys = os.DirFS(*dir)
	}
	names, ok := selectSkills(fsys, fsx.Args())
	if !ok {
		return 2
	}
	progs, err := skillPrograms(fsys, names)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost skills check:", err)
		return 2
	}
	a, err := loadAdapters()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost:", err)
		return 2
	}
	name, source := resolveActiveImpl(a, *impl)
	if name == "" {
		fmt.Fprintln(os.Stderr, "bifrost: no impl available")
		return 2
	}
	im, err := a.resolveOne(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost: "+err.Error())
		return 2
	}
	tmp, err := os.MkdirTemp("", "bifrost-skills-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost skills check:", err)
		return 2
	}
	defer os.RemoveAll(tmp)

	fmt.Fprintf(os.Stderr, "# checking %d blocks on %s (%s)\n", len(progs), name, source)
	failed := 0
	for i, p := range progs {
		var files []string
		blocks := append(append([]shenBlock(nil), p.Before...), p.Block)
		for j, bl := range blocks {
			f := filepath.Join(tmp, fmt.Sprintf("check-%03d-%02d.shen", i, j))
			if err := os.WriteFile(f, []byte(bl.Code), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "bifrost skills check:", err)
				return 2
			}
			files = append(files, f)
		}
		expr := checkExpr(blocks, files)
		r := runInvocation(buildArgv(im, aCase{Mode: "eval", Expr: expr}, ""), timeoutDefault, true, "")
		pass, why := judgeCheck(p.Block.Mode, r.Out)
		if r.Timeout {
			pass, why = false, "timed out"
		} else if pass && r.Rc != 0 {
			pass, why = false, "host exited unsuccessfully"
		}
		where := path.Clean(p.Block.File) + fmt.Sprintf(":%d", p.Block.Line)
		mode := p.Block.Mode
		if p.Block.Untyped {
			mode = "untyped"
		}
		if pass {
			fmt.Printf("PASS %s (%s)\n", where, mode)
		} else {
			failed++
			fmt.Printf("FAIL %s (%s): %s\n", where, mode, why)
		}
		if *verbose || !pass {
			for _, l := range strings.Split(strings.TrimRight(r.Out, "\n"), "\n") {
				fmt.Printf("    | %s\n", l)
			}
		}
	}
	fmt.Printf("%d blocks, %d failed (%s)\n", len(progs), failed, name)
	if failed > 0 {
		return 1
	}
	return 0
}
