package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Frozen from run.go at 3d476c6. Keep independent of the Shen adapter.
func priorSubTokens(tok string, subs map[string]string) string {
	var pairs []string
	for k, v := range subs {
		pairs = append(pairs, k, v)
	}
	return strings.NewReplacer(pairs...).Replace(tok)
}

// priorLauncherArgv applies an adapter's optional command prefix (for example
// ["node"] for a JavaScript launcher). Templates may include the prefix for
// backwards compatibility; in that case it is not duplicated.
func priorLauncherArgv(cfg Adapter, argv []string) []string {
	if len(cfg.Launcher) == 0 {
		return argv
	}
	if len(argv) >= len(cfg.Launcher) {
		match := true
		for i := range cfg.Launcher {
			if argv[i] != cfg.Launcher[i] {
				match = false
				break
			}
		}
		if match {
			return argv
		}
	}
	out := make([]string, 0, len(cfg.Launcher)+len(argv))
	out = append(out, cfg.Launcher...)
	return append(out, argv...)
}

func priorBuildArgv(impl Impl, c aCase, programsDir string) []string {
	subs := map[string]string{"{bin}": impl.Bin}
	var tmpl []string
	switch c.Mode {
	case "eval":
		subs["{expr}"] = c.Expr
		tmpl = impl.Cfg.Eval
	case "script":
		prog := c.Program
		if !filepath.IsAbs(prog) {
			prog = filepath.Join(programsDir, prog)
		}
		abs, _ := filepath.Abs(prog)
		subs["{file}"] = abs
		if len(impl.Cfg.MatrixScript) > 0 {
			subs["{literal}"] = priorShenLiteral(abs)
		}
		tmpl = impl.Cfg.Script
	case "version":
		tmpl = impl.Cfg.Version
		if tmpl == nil {
			subs["{expr}"] = "(version)"
			tmpl = impl.Cfg.Eval
		}
	case "repl-eof":
		tmpl = impl.Cfg.Repl
		if tmpl == nil {
			tmpl = impl.Cfg.Eval
		}
	default:
		tmpl = impl.Cfg.Eval
	}
	out := make([]string, len(tmpl))
	for i, t := range tmpl {
		out[i] = priorSubTokens(t, subs)
	}
	return priorLauncherArgv(impl.Cfg, out)
}

func priorShenLiteral(text string) string {
	parts := strings.Split(text, "\"")
	if len(parts) == 1 {
		return "\"" + text + "\""
	}
	return "(@s \"" + strings.Join(parts, "\" (n->string 34) \"") + "\")"
}

func TestAdapterCommandsAgainstPriorLauncher(t *testing.T) {
	n := 0
	for _, mode := range []string{"eval", "script", "version", "repl-eof", "other"} {
		for _, prefix := range [][]string{nil, {"node"}, {"node", "--expose-gc"}} {
			for _, tmpl := range [][]string{nil, {}, {"node", "{bin}", "--expr={expr}", "{file}", "{literal}"}, {"{expr}{bin}", "{bin}{expr}", "{foo}", "λ{file}.{literal}"}, {"node", "--expose-gc", "{bin}"}} {
				for _, alt := range [][]string{nil, {}, {"{bin}", "-e", "{expr}", "{file}", "{literal}"}} {
					for _, value := range []string{"", "λ", "{expr}", "{bin}", "a b", "a\"b", "c#34;", "a\nb"} {
						for _, matrix := range [][]string{nil, {"{literal}"}} {
							im := Impl{Bin: "{expr}" + value, Cfg: Adapter{Launcher: prefix, Eval: tmpl, Script: tmpl, Version: alt, Repl: alt, MatrixScript: matrix}}
							c := aCase{Mode: mode, Program: "p" + value, Expr: value}
							want := priorBuildArgv(im, c, "base")
							got := buildArgv(im, c, "base")
							if !reflect.DeepEqual(got, want) {
								t.Fatalf("%s %+v %q: got %q want %q", mode, im.Cfg, value, got, want)
							}
							n++
						}
					}
				}
			}
		}
	}
	t.Logf("%d comparisons", n)
}
