package main

import (
	"slices"
	"testing"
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
		method, tools, argv := installPlan("my port", x.override, &spec)
		if method != x.method || !slices.Equal(tools, x.needs) || !slices.Equal(argv, x.argv) {
			t.Errorf("%q returned %q %q %q", x.override, method, tools, argv)
		}
	}
}
