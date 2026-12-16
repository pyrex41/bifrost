package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNativeLaunch(t *testing.T) {
	if dst := os.Getenv("BIFROST_TEST_ARGS"); dst != "" {
		b, _ := json.Marshal(os.Args[3:])
		if os.WriteFile(dst, b, 0600) != nil {
			os.Exit(10)
		}
		os.Exit(17)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dst := filepath.Join(dir, "captured args")
	config := filepath.Join(dir, "ports.json")
	t.Setenv("BIFROST_TEST_ARGS", dst)
	t.Setenv("BIFROST_ADAPTERS", config)
	if _, err := loadAdapters(); err == nil {
		t.Fatal("missing explicit registry was ignored")
	}
	b, _ := json.Marshal(map[string]Adapter{"custom": {DefaultPaths: []string{exe}, Launcher: []string{exe, "-test.run=^TestNativeLaunch$", "--"}}})
	if err := os.WriteFile(config, b, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.names(), []string{"custom"}) {
		t.Fatal(a.names())
	}
	args := []string{"--impl", "x y", "", "--", "{expr}", "$(echo nope)"}
	for _, prefix := range [][]string{{"custom"}, {"exec", "custom"}} {
		if code := run(append(prefix, args...)); code != 17 {
			t.Fatal(code)
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if json.Unmarshal(data, &got) != nil || !slices.Equal(got, append([]string{exe}, args...)) {
			t.Fatal(string(data))
		}
		os.Remove(dst)
	}
}

func TestLiteralArguments(t *testing.T) {
	if got := subTokens("{expr}", map[string]string{"{expr}": "{bin}", "{bin}": "foo"}); got != "{bin}" {
		t.Fatal(got)
	}
	a := Adapter{ScriptFooter: "loaded"}
	r := runResult{Out: "loaded\nloaded\n"}
	if a.programOutput("eval", r) != r.Out || a.programOutput("script", r) != "loaded" {
		t.Fatal("footer")
	}
	r.Rc = 1
	if a.programOutput("script", r) != r.Out {
		t.Fatal("lost diagnostics")
	}
}
