package main

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/pyrex41/shen-go/kl"
)

// Only trusted build products are evaluated. CLI arguments and child output
// cross the VM boundary as typed values, never as executable source.
//
//go:embed shen/generated/*.kl
var controllerImage embed.FS

// Shen/Go's symbol table is global. Serialize entry even when several
// workers finish simultaneously.
var controller struct {
	sync.Mutex
	vm    kl.ControlFlow
	ready bool
}

func shenCall(name string, args ...kl.Obj) kl.Obj {
	controller.Lock()
	defer controller.Unlock()
	vm := &controller.vm
	if !controller.ready {
		files, err := fs.Glob(controllerImage, "shen/generated/*.kl")
		if err != nil {
			panic(err)
		}
		for _, file := range files {
			data, err := controllerImage.ReadFile(file)
			if err != nil {
				panic(err)
			}
			forms, err := kl.ReadForms(strings.NewReader(string(data)))
			if err != nil {
				panic(err)
			}
			for _, form := range forms {
				checked(kl.Eval(vm, form))
			}
		}
		kl.InstallKernelFast()
		checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("shen.initialise"))))
		controller.ready = true
	}
	return checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol(name)), args...))
}

func checked(v kl.Obj) kl.Obj {
	if kl.IsError(v) {
		panic(fmt.Errorf("Shen controller: %s", kl.ObjString(v)))
	}
	return v
}

func shenStrings(xs []string) kl.Obj {
	v := kl.Nil
	for i := len(xs) - 1; i >= 0; i-- {
		v = kl.Cons(kl.MakeString(xs[i]), v)
	}
	return v
}

func route(args []string) string {
	return kl.GetSymbol(shenCall("bf.route", shenStrings(args)))
}

func reorderArgs(args []string, flags ...string) []string {
	return stringList(shenCall("bf.reorder", shenStrings(args), shenStrings(flags), kl.Nil))
}
func stringList(v kl.Obj) []string {
	values := kl.ListToSlice(v)
	result := make([]string, len(values))
	for i, v := range values {
		result[i] = kl.GetString(v)
	}
	return result
}

func controllerBool(b bool) kl.Obj {
	if b {
		return kl.True
	}
	return kl.False
}
func listObjects(items []kl.Obj) kl.Obj {
	list := kl.Nil
	for i := len(items) - 1; i >= 0; i-- {
		list = kl.Cons(items[i], list)
	}
	return list
}
