// Command bifrost is the Go implementation of the Bifrost cross-implementation
// Shen meta test harness AND the Roswell-style front door for Shen across all
// ports. The differential test matrix is the default invocation; front-door
// verbs (run/eval/repl/impls/use/env/install/build/bench/skills) are added as subcommands.
//
// It embeds the adapters.json registry and case corpus, making the binary self-contained for
// `go install` and release downloads, overridable via $BIFROST_ADAPTERS or a
// local ./adapters.json.
package main

import (
	"flag"
	"fmt"
	"os"
)

// newFlagSet returns a FlagSet that reports parse errors instead of exiting, so
// each verb handler controls its own exit code.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	action := route(args)
	if action == "skills" { // needs no adapters to list or install
		return cmdSkills(args[1:])
	}
	if action != "matrix" {
		a, err := loadAdapters()
		if err != nil {
			fmt.Fprintln(os.Stderr, "bifrost:", err)
			return 2
		}
		verb, rest := args[0], args[1:]
		switch action {
		case "launch":
			return cmdLaunch(verb, rest, a)
		case "impls":
			return cmdImpls(rest, a)
		case "use":
			return cmdUse(rest, a)
		case "env":
			return cmdEnv(rest, a)
		case "install":
			return cmdInstall(rest, a)
		case "build":
			return cmdBuild(rest, a)
		case "bench":
			return cmdBench(rest)
		}
	}
	// Default: the differential test matrix.
	return runMatrix(args)
}
