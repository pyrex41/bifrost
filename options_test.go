package main

import (
	"bytes"
	"errors"
	"flag"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/pyrex41/shen-go/kl"
)

func reorderArgs(args []string, flags ...string) []string {
	return stringList(shenCall("bf.reorder", shenStrings(args), shenStrings(flags), kl.Nil))
}

// Keep the old standard-library grammar as an independent oracle. The
// command schema is shared, but Go parses and formats its own diagnostics.
func TestShenCommandFlags(t *testing.T) {
	for _, command := range []string{"bifrost", "bifrost eval", "bifrost run", "bifrost repl", "bifrost use", "bifrost impls", "bifrost build", "bifrost install", "bifrost skills install", "bifrost skills check", "bifrost bench"} {
		schema := stringList(shenCall("bf.option-spec", kl.MakeString(command)))
		cases := [][]string{{}, {"--help"}, {"--unknown"}, {"---"}, {"--=bad"}, {"-"}, {"x", "--", "-arg"}, {"--expr=1", "-e", "2"}, {"-e", "2", "-expr=3"}, {"--samples=bad", "--samples=10"}, {"--iterations=0x10", "--samples=1_000"}, {"--samples=9223372036854775808"}, {"--samples=0", "--iterations", "-1"}, {"--force=TRUE", "--force=0"}, {"--impl", "-x", "file"}}
		var names []string
		for row := schema; len(row) > 0; row = row[4:] {
			key := "--" + row[0]
			if row[1] != "bool" {
				names = append(names, row[0])
			}
			cases = append(cases, []string{key}, []string{key + "="}, []string{"x", key + "=bad value"}, []string{key + "=1", key + "=0"})
		}
		for _, args := range cases {
			var output bytes.Buffer
			parser := flag.NewFlagSet(command, flag.ContinueOnError)
			parser.SetOutput(&output)
			var expr string
			for row := schema; len(row) > 0; row = row[4:] {
				if row[0] == "expr" || row[0] == "e" {
					parser.StringVar(&expr, row[0], "", row[3])
					continue
				}
				switch row[1] {
				case "string":
					parser.String(row[0], row[2], row[3])
				case "bool":
					parser.Bool(row[0], false, row[3])
				case "int":
					if row[0] == "samples" {
						parser.Int(row[0], 10, row[3])
					} else {
						parser.Int(row[0], 500, row[3])
					}
				default:
					t.Fatal(row[1])
				}
			}
			ordered := args
			if command != "bifrost" {
				ordered = reorderArgs(args, names...)
			}
			err := parser.Parse(ordered)
			values, rest, msg := decodeOptions(command, args)
			if msg != output.String() || (err != nil) != (msg != "") {
				t.Fatalf("%s %q: got %q want %q", command, args, msg, output.String())
			}
			if err != nil {
				continue
			}
			if !slices.Equal(rest, parser.Args()) {
				t.Fatalf("%s %q trailing %q want %q", command, args, rest, parser.Args())
			}
			want := map[string]string{}
			add := func(f *flag.Flag) {
				key := f.Name
				if key == "e" {
					key = "expr"
				}
				want[key] = f.Value.String()
			}
			if command == "bifrost bench" {
				parser.VisitAll(add)
			} else {
				parser.Visit(add)
			}
			if !reflect.DeepEqual(values, want) {
				t.Fatalf("%s %q got %v want %v", command, args, values, want)
			}
		}
	}
}

func TestShenCount(t *testing.T) {
	cases := []string{"", "+", "-", "_1", "1_", "0__7", "0b_", "0x_FF", "0Xdead_BEEF", "-0o777", "+010", "-0", "0_0", "09", "00x1", "1.5", "1e4", "2 3", "٣", "９", "-9223372036854775808", "-9223372036854775809", "9223372036854775807", "9223372036854775808", "18446744073709551616", "18446744073709551616x", "0x8000000000000000", "-0x8000000000000000"}
	for _, base := range []int{2, 8, 10, 16} {
		prefix := map[int]string{2: "0b", 8: "0o", 16: "0x"}[base]
		for _, n := range []uint64{0, 1, 9, 10, 999, 1<<53 - 1, 1<<53 + 1, 1<<63 - 1, 1 << 63, 1<<64 - 1} {
			token := prefix + strconv.FormatUint(n, base)
			cases = append(cases, token, "-"+token, token+"0")
		}
	}
	for _, token := range cases {
		n, err := strconv.ParseInt(token, 0, 64)
		want := []string{"ok", strconv.FormatInt(n, 10)}
		if errors.Is(err, strconv.ErrRange) {
			want = []string{"value out of range"}
		} else if err != nil {
			want = []string{"parse error"}
		}
		got := stringList(shenCall("bf.read-count", kl.MakeString(token)))
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q want %q", token, got, want)
		}
	}
}
