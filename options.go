package main

import (
	"fmt"
	"os"

	"github.com/pyrex41/shen-go/kl"
)

// Shen owns the command grammar and returns occurrences newest first.
func commandFlags(name string, args []string) (map[string]string, []string, bool) {
	opts, rest, msg := decodeOptions(name, args)
	if msg != "" {
		fmt.Fprint(os.Stderr, msg)
		return nil, nil, false
	}
	return opts, rest, true
}

func decodeOptions(name string, args []string) (map[string]string, []string, string) {
	result := kl.ListToSlice(shenCall("bf.command-flags", kl.MakeString(name), shenStrings(args)))
	switch kl.GetString(result[0]) {
	case "error":
		return nil, nil, kl.GetString(result[1])
	case "quote":
		return nil, nil, fmt.Sprintf("%s%q%s", kl.GetString(result[1]), kl.GetString(result[2]), kl.GetString(result[3]))
	case "ok":
		fields := stringList(result[1])
		opts := make(map[string]string)
		for i := len(fields) - 2; i >= 0; i -= 2 {
			opts[fields[i]] = fields[i+1]
		}
		return opts, stringList(result[2]), ""
	default:
		panic("unexpected Shen flag result")
	}
}
