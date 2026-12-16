package main

import (
	"reflect"
	"testing"

	"github.com/pyrex41/shen-go/kl"
)

func TestExpandPortSelection(t *testing.T) {
	known := []string{"shen-cl", "shen-go", "shen-joy"}
	got, err := expandPortSelection([]string{"shen-joy", "shen-go", "shen-joy"}, known)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"shen-joy", "shen-go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("selection = %v, want %v", got, want)
	}
	got, err = expandPortSelection([]string{"all"}, known)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, known) {
		t.Fatalf("all = %v, want %v", got, known)
	}
}

func TestExpandPortSelectionRejectsUnknown(t *testing.T) {
	if _, err := expandPortSelection([]string{"shen-missing"}, []string{"shen-go"}); err == nil {
		t.Fatal("unknown port was accepted")
	}
}

func TestExpandPortSelectionEnv(t *testing.T) {
	args := []string{"--root", "old", "p", "--root=dir with space", "q", "--", "bifrost", "", "--root=literal", "--"}
	fields := kl.ListToSlice(shenCall("bf.env-options", shenStrings(args), kl.MakeString("base"), kl.Nil))
	if kl.GetSymbol(fields[0]) != "ready" || kl.GetString(fields[1]) != "dir with space" || !reflect.DeepEqual(stringList(fields[2]), []string{"p", "q"}) {
		t.Fatal("root or port order changed")
	}
	got := stringList(shenCall("bf.env-argv", shenStrings([]string{"dir with space/p", "dir with space/q"}), fields[3], kl.MakeString(""), kl.MakeString("this build")))
	want := []string{"nix", "shell", "path:dir with space/p#toolchain", "path:dir with space/q#toolchain", "--command", "this build", "", "--root=literal", "--"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q != %q", got, want)
	}
	for _, flag := range []string{"--root", "-", "--typo"} {
		bad := kl.ListToSlice(shenCall("bf.env-options", shenStrings([]string{flag}), kl.MakeString(""), kl.Nil))
		if kl.GetSymbol(bad[0]) != "invalid" || kl.GetString(bad[1]) != flag {
			t.Fatalf("accepted %q", flag)
		}
	}
	for shell, want := range map[string]string{"": "sh", "bifrost": "this build", "my shell": "my shell"} {
		got := stringList(shenCall("bf.env-command", kl.Nil, kl.MakeString(shell), kl.MakeString("this build")))
		if !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("shell %q became %q", shell, got)
		}
	}
}
