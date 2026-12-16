//go:build !referencekernel

package main

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	"github.com/pyrex41/shen-go/kl"
)

func TestDefinitionIndex(t *testing.T) {
	files, err := fs.Glob(controllerImage, "shen/generated/*.kl")
	if err != nil {
		t.Fatal(err)
	}
	index := map[string]string{}
	for _, f := range files {
		if f == startupFile {
			continue
		}
		data, err := controllerImage.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		forms, err := kl.ReadForms(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		before := len(index)
		indexDefinitions(index, string(data))
		if len(index)-before != len(forms) {
			t.Fatalf("%s indexed %d forms, want %d", f, len(index)-before, len(forms))
		}
		for _, form := range forms {
			name := kl.GetSymbol(kl.Car(kl.Cdr(form)))
			parsed, e := kl.ReadForms(strings.NewReader(index[name]))
			if e != nil || len(parsed) != 1 || !kl.Equal(parsed[0], form) {
				t.Fatalf("%s mismatch for %s: %v", f, name, e)
			}
		}
	}
}

// Compute reachability independently over the complete reader output.
// Start each root with a fresh pending set so no earlier call can hide a miss.
func TestLinkClosure(t *testing.T) {
	files, err := fs.Glob(controllerImage, "shen/generated/*.kl")
	if err != nil {
		t.Fatal(err)
	}
	defs := map[string]kl.Obj{}
	for _, f := range files {
		if f == startupFile {
			continue
		}
		data, err := controllerImage.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		forms, err := kl.ReadForms(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for _, form := range forms {
			defs[kl.GetSymbol(kl.Car(kl.Cdr(form)))] = form
		}
	}
	for root := range defs {
		want := map[string]bool{}
		var visit func(kl.Obj)
		visit = func(v kl.Obj) {
			if ok, tail := kl.IsPair(v); ok {
				visit(kl.Car(v))
				visit(tail)
				return
			}
			if !kl.IsSymbol(v) {
				return
			}
			name := kl.GetSymbol(v)
			if body, ok := defs[name]; ok && !want[name] {
				want[name] = true
				visit(body)
			}
		}
		visit(kl.MakeSymbol(root))
		seen := map[string]bool{}
		read := kl.MakeNative(func(c *kl.ControlFlow) {
			v := c.Get(1)
			if kl.IsSymbol(v) {
				name := kl.GetSymbol(v)
				if f, ok := defs[name]; ok && !seen[name] {
					seen[name] = true
					c.Return(f)
					return
				}
			}
			c.Return(kl.Nil)
		}, 1)
		actual := kl.ListToSlice(startupCall("bf.link", kl.MakeSymbol(root), read, kl.Nil))
		for _, form := range actual {
			name := kl.GetSymbol(kl.Car(kl.Cdr(form)))
			if !want[name] || !kl.Equal(defs[name], form) {
				t.Fatalf("%s unexpected definition %s", root, name)
			}
			delete(want, name)
		}
		if len(want) != 0 {
			t.Fatalf("%s missing definitions %v", root, want)
		}
	}
}

func TestDefinitionBoundaries(t *testing.T) {
	const first = "(defun first () \"(title)\n(defun bogus () true)\n)))\")"
	const second = "(defun second () (first))"
	index := map[string]string{}
	indexDefinitions(index, first+"\r\n  "+second+"\n")
	if len(index) != 2 || index["first"] != first || index["second"] != second {
		t.Fatalf("wrong boundaries: %q", index)
	}
	for _, s := range []string{first, second} {
		if _, err := kl.ReadForm(s); err != nil {
			t.Fatal(err)
		}
	}
}
