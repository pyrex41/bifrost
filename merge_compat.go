package main

import (
	"flag"
	"os"
	"strings"
)

// newFlagSet is used by the THORN proof command while the Shen-first CLI
// continues to parse its normal commands through the shared Shen controller.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

// proofReorderArgs permits proof flags after its positional problem path. The
// named value flags consume their following argument while preserving all
// other arguments verbatim.
func proofReorderArgs(args []string, valueFlags ...string) []string {
	values := map[string]bool{}
	for _, name := range valueFlags {
		values[name] = true
	}
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			name := strings.TrimLeft(arg, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
			} else if values[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			positional = append(positional, arg)
		}
	}
	return append(flags, positional...)
}

// subTokens performs one literal substitution pass. A replacement is not
// recursively expanded, so values containing another placeholder stay intact.
func subTokens(token string, substitutions map[string]string) string {
	if value, ok := substitutions[token]; ok {
		return value
	}
	return token
}

func (a Adapter) programOutput(mode string, r runResult) string {
	if mode != "script" || r.Rc != 0 || a.ScriptFooter == "" {
		return r.Out
	}
	footer := a.ScriptFooter + "\n"
	if !strings.HasSuffix(r.Out, footer) {
		return r.Out
	}
	return strings.TrimSuffix(strings.TrimSuffix(r.Out, footer), "\n")
}
