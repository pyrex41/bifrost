package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/pyrex41/shen-go/kl"
)

func TestShenInstallPlan(t *testing.T) {
	spec := InstallSpec{Method: "git-build", Needs: []string{"git", "make"}, LuaVersion: "5.1", Version: "2.0"}
	for _, x := range []struct {
		override, method string
		needs, argv      []string
	}{
		{"", "git-build", []string{"git", "make"}, nil},
		{"brew", "brew", []string{"brew"}, []string{"brew", "install", "my port"}},
		{"npm", "npm", []string{"npm"}, []string{"npm", "install", "-g", "my port"}},
		{"luarocks", "luarocks", []string{"luarocks"}, []string{"luarocks", "--lua-version=5.1", "install", "my port", "2.0"}},
		{"invalid", "invalid", nil, nil},
	} {
		plan := kl.ListToSlice(installPlan("my port", x.override, &spec))
		method, tools, argv := kl.GetString(plan[0]), stringList(plan[1]), stringList(plan[2])
		if method != x.method || !slices.Equal(tools, x.needs) || !slices.Equal(argv, x.argv) {
			t.Errorf("%q returned %q %q %q", x.override, method, tools, argv)
		}
	}
}

func TestInstallRecipeSubstitution(t *testing.T) {
	for _, arg := range []string{"", "{out}", "-o{out}", "a{out}{out}x", "{", "{ou", "{ou{out}", "é{out}"} {
		out := "folder a/{out}"
		got := kl.GetString(shenCall("bf.recipe-arg", kl.MakeString(arg), kl.MakeString(out), kl.MakeString("{out}"), kl.MakeString("")))
		if want := strings.ReplaceAll(arg, "{out}", out); got != want {
			t.Errorf("%q: got %q want %q", arg, got, want)
		}
	}
}

// Exercise these transitions in each embedded kernel, without consulting
// the local package manager or invoking a toolchain.
func TestShenInstallDecisions(t *testing.T) {
	for _, tc := range []struct {
		status, bin    string
		force, current bool
		code           int
		message        string
	}{
		{"experimental", "port", false, true, 0, "already installed"},
		{"experimental", "port", false, false, 2, "is not kernel 43.7; installing one\nbifrost: p is experimental"},
		{"experimental", "", false, false, 2, "experimental"},
		{"experimental", "port", true, true, -1, ""},
		{"production", "port", false, false, -1, "is not kernel 43.7"},
	} {
		fields := kl.ListToSlice(shenCall("bf.begin-install", kl.MakeString("p"), kl.MakeString("43.7"), kl.MakeString(tc.status), controllerBool(tc.force), kl.MakeString(tc.bin), controllerBool(tc.current)))
		text := kl.GetString(fields[1]) + kl.GetString(fields[2])
		if int(kl.GetNumber(fields[0])) != tc.code || !strings.Contains(text, tc.message) || (tc.message == "" && text != "") {
			t.Fatalf("%+v: %q", tc, text)
		}
	}
	for _, tc := range []struct {
		bin            string
		built, matches bool
		code           int
		message        string
	}{
		{"", false, false, 1, "install of p failed."},
		{"", true, false, 1, "still not found; set $BIFROST_?"},
		{"port", true, false, 1, "does not report kernel 43.7"},
		{"port", true, true, 0, "installed p -> port"},
	} {
		fields := kl.ListToSlice(shenCall("bf.finish-install", kl.MakeString("p"), kl.MakeString(""), kl.MakeString("43.7"), controllerBool(tc.built), kl.MakeString(tc.bin), controllerBool(tc.matches)))
		if int(kl.GetNumber(fields[0])) != tc.code || !strings.Contains(kl.GetString(fields[1])+kl.GetString(fields[2]), tc.message) {
			t.Fatalf("%+v", tc)
		}
	}
}

func TestShenInstallGuardOrder(t *testing.T) {
	var calls []string
	io := kl.MakeNative(func(c *kl.ControlFlow) {
		row := kl.ListToSlice(c.Get(1))
		op := kl.GetSymbol(row[0])
		command := stringList(row[2])[0]
		calls = append(calls, op+" "+command)
		c.Return(controllerBool(command != "absent" && command != "failure"))
	}, 1)
	step := func(name string, guard ...string) kl.Obj {
		return listObjects([]kl.Obj{kl.MakeString("work"), shenStrings([]string{name}), shenStrings(guard)})
	}
	plan := listObjects([]kl.Obj{step("skip", "present"), step("fetch", "absent"), step("failure"), step("unreachable")})
	if shenCall("bf.run-recipe", plan, io) != kl.False || !slices.Equal(calls, []string{"guard present", "guard absent", "run fetch", "run failure"}) {
		t.Fatalf("recipe calls %v", calls)
	}
}
