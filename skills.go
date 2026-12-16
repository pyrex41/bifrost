package main

import (
	"bufio"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pyrex41/shen-go/kl"
)

// The agent skills ride in the binary, so `bifrost skills install` works from a
// `go install` or a release download with no checkout.
//
//go:embed skills
var embeddedSkills embed.FS

// skillsRoot is the embedded skills/ directory: one folder per skill.
func skillsRoot() fs.FS {
	sub, err := fs.Sub(embeddedSkills, "skills")
	if err != nil {
		panic(err)
	}
	return sub
}

// skillNames lists the skills in fsys: each top-level directory that holds a
// SKILL.md.
func skillNames(fsys fs.FS) []string {
	entries, _ := fs.ReadDir(fsys, ".")
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := fs.Stat(fsys, path.Join(e.Name(), "SKILL.md")); err == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// skillDescription reads the description line of a SKILL.md's front matter.
func skillDescription(fsys fs.FS, name string) string {
	f, err := fsys.Open(path.Join(name, "SKILL.md"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	state := "before"
	for sc.Scan() {
		step := stringList(shenCall("bf.skill-header", kl.MakeString(state), kl.MakeString(strings.TrimRight(sc.Text(), "\r"))))
		state = step[0]
		if state == "done" {
			return strings.TrimSpace(step[1])
		}
	}
	return ""
}

// Shen/Go indexes Unicode scalars, while the listing and Shen/JIT use bytes.
func skillListRow(name, description string) string {
	octets := make([]string, len(description))
	for i := range octets {
		octets[i] = description[i : i+1]
	}
	return kl.GetString(shenCall("bf.skill-list-row", kl.MakeString(name), shenStrings(octets), kl.MakeString("…")))
}

func cmdSkills(rest []string) int {
	if len(rest) == 0 || rest[0] == "-h" || rest[0] == "--help" || rest[0] == "help" {
		fmt.Fprint(os.Stderr, skillsUsage)
		if len(rest) == 0 {
			return 2
		}
		return 0
	}
	switch rest[0] {
	case "list":
		for _, n := range skillNames(skillsRoot()) {
			fmt.Println(skillListRow(n, skillDescription(skillsRoot(), n)))
		}
		return 0
	case "install":
		return cmdSkillsInstall(rest[1:])
	case "check":
		return cmdSkillsCheck(rest[1:])
	}
	fmt.Fprintf(os.Stderr, "bifrost skills: unknown action %q\n%s", rest[0], skillsUsage)
	return 2
}

const skillsUsage = `usage:
  bifrost skills list
  bifrost skills install --target TARGET [--project DIR] [--force] [--dry-run] [SKILL...]
  bifrost skills install --target raw --dir DIR [--force] [SKILL...]
  bifrost skills check [--impl PORT] [--dir DIR] [-v] [SKILL...]

targets: claude, codex, pi, opencode, all (the four harnesses), raw (Markdown only)
  claude    ~/.claude/skills            DIR/.claude/skills
  codex     ~/.agents/skills            DIR/.agents/skills
  pi        ~/.pi/agent/skills          DIR/.pi/skills
  opencode  ~/.config/opencode/skills   DIR/.opencode/skills
--project DIR installs into the project instead of your home directory.
check typechecks every shen block in the skills on a port (see skills/README.md).
`

func cmdSkillsInstall(rest []string) int {
	fsx := newFlagSet("bifrost skills install")
	target := fsx.String("target", "", "claude, codex, pi, opencode, all or raw")
	project := fsx.String("project", "", "install into this project instead of $HOME")
	dir := fsx.String("dir", "", "destination for --target raw")
	force := fsx.Bool("force", false, "replace skills that are already installed")
	dry := fsx.Bool("dry-run", false, "print what would be written")
	if err := fsx.Parse(reorderArgs(rest, "target", "project", "dir")); err != nil {
		return 2
	}
	names, ok := selectSkills(skillsRoot(), fsx.Args())
	if !ok {
		return 2
	}
	plan := shenCall("bf.skill-plan", kl.MakeString(*target), controllerBool(*project != ""), kl.MakeString(*dir))
	base := *project
	if base == "" && *target != "" && *dir == "" && *target != "raw" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "bifrost skills install:", err)
			return 2
		}
		base = home
	}
	if kl.IsSymbol(plan) {
		switch kl.GetSymbol(plan) {
		case "missing":
			fmt.Fprint(os.Stderr, "bifrost skills install: need --target\n"+skillsUsage)
		case "missing-dir":
			fmt.Fprintln(os.Stderr, "bifrost skills install: --target raw needs --dir DIR")
		case "unexpected-dir":
			fmt.Fprintln(os.Stderr, "bifrost skills install: --dir is only for --target raw; use --project")
		default:
			fmt.Fprintf(os.Stderr, "bifrost skills install: unknown target %q\n%s", *target, skillsUsage)
		}
		return 2
	}
	rc := 0
	for _, row := range kl.ListToSlice(plan) {
		pair := stringList(row)
		name, root := pair[0], pair[1]
		if name != "raw" {
			root = filepath.Join(base, filepath.FromSlash(root))
		}
		for _, n := range names {
			to := filepath.Join(root, n)
			if *dry {
				fmt.Printf("would install %s -> %s\n", n, to)
			}
			if err := installSkill(skillsRoot(), n, to, name == "raw", *force, *dry); err != nil {
				fmt.Fprintf(os.Stderr, "bifrost skills install: %s: %v\n", name, err)
				rc = 1
				continue
			}
			if !*dry {
				fmt.Printf("installed %s -> %s\n", n, to)
			}
		}
	}
	return rc
}

func selectSkills(fsys fs.FS, args []string) ([]string, bool) {
	all := skillNames(fsys)
	selection := shenCall("bf.skill-selection", shenStrings(all), shenStrings(args))
	result := kl.ListToSlice(selection)
	if len(result) > 0 && kl.IsSymbol(result[0]) {
		fmt.Fprintf(os.Stderr, "bifrost skills: no skill %q (have: %s)\n", kl.GetString(result[1]), strings.Join(all, ", "))
		return nil, false
	}
	return stringList(selection), true
}

// installSkill supplies filesystem operations to the shared Shen installer.
// No destination is moved until every selected file has been staged.
func installSkill(fsys fs.FS, name, dest string, mdOnly, force, dry bool) error {
	_, err := os.Lstat(dest)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	action := shenCall("bf.skill-action", controllerBool(err == nil), controllerBool(force), controllerBool(dry))
	if kl.GetSymbol(action) == "refuse" {
		return fmt.Errorf("%s exists (use --force to replace it)", dest)
	}
	var files []string
	if err := fs.WalkDir(fsys, name, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, strings.TrimPrefix(p, name+"/"))
		}
		return err
	}); err != nil {
		return err
	}
	files = stringList(shenCall("bf.skill-files", controllerBool(mdOnly), shenStrings(files)))
	if len(files) == 0 {
		return fmt.Errorf("empty skill")
	}
	if kl.GetSymbol(action) == "preview" {
		for _, file := range files {
			fmt.Printf("  %s\n", filepath.Join(dest, filepath.FromSlash(file)))
		}
		return nil
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(parent, ".bifrost-")
	if err != nil {
		return err
	}
	stage, old := filepath.Join(temp, "new"), filepath.Join(temp, "old")
	return publishSkill(action, func(op string) error {
		switch op {
		case "copy":
			for _, file := range files {
				b, err := fs.ReadFile(fsys, path.Join(name, file))
				if err != nil {
					return err
				}
				out := filepath.Join(stage, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
					return err
				}
				if err := os.WriteFile(out, b, 0644); err != nil {
					return err
				}
			}
			return nil
		case "backup":
			return os.Rename(dest, old)
		case "place":
			return os.Rename(stage, dest)
		case "restore":
			return os.Rename(old, dest)
		case "discard":
			return os.RemoveAll(temp)
		default:
			return fmt.Errorf("unknown skill operation %q", op)
		}
	})
}

// The callback is scoped to this call. It must not reenter the controller.
func publishSkill(action kl.Obj, step func(string) error) error {
	io := kl.MakeNative(func(c *kl.ControlFlow) {
		msg := ""
		if err := step(kl.GetSymbol(c.Get(1))); err != nil {
			msg = err.Error()
		}
		c.Return(kl.MakeString(msg))
	}, 1)
	if msg := kl.GetString(shenCall("bf.publish-skill", action, io)); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	return nil
}
