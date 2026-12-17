package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/pyrex41/shen-go/kl"
)

// Only trusted build products are evaluated. CLI arguments and child output
// cross the VM boundary as typed values, never as executable source.
//
// Shen/Go's symbol table is global. Serialize entry even when several
// workers finish simultaneously.
var controller struct {
	sync.Mutex
	vm             kl.ControlFlow
	started, ready bool
	pending        map[string]string
	reader         bufio.Reader
}

const startupFile = "shen/generated/startup.kl"

func loadControllerFile(file string) {
	data, err := controllerImage.ReadFile(file)
	if err != nil {
		panic(err)
	}
	if !referenceKernel && file != startupFile {
		indexDefinitions(controller.pending, string(data))
		return
	}
	forms, err := kl.ReadForms(strings.NewReader(string(data)))
	if err != nil {
		panic(err)
	}
	for _, form := range forms {
		checked(kl.Eval(&controller.vm, form))
	}
}

// Only generated defuns enter the index. TestDefinitionIndex checks every
// boundary against the complete KLambda reader, including multiline strings.
func indexDefinitions(index map[string]string, data string) {
	// KLambda strings end at the next double quote, even across lines.
	start, depth, quoted := 0, 0, false
	for i, ch := range data {
		if ch == '"' {
			if depth == 0 {
				panic("unexpected top-level controller string")
			}
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch ch {
		case '(':
			if depth == 0 {
				start = i
			}
			depth++
		case ')':
			if depth == 0 {
				panic("unexpected closing parenthesis")
			}
			depth--
			if depth != 0 {
				continue
			}
			form := data[start : i+1]
			raw, def := strings.CutPrefix(form, "(defun ")
			name, _, ok := strings.Cut(raw, " ")
			if !def || !ok || name == "" || index[name] != "" {
				panic("invalid controller definition: " + name)
			}
			index[name] = form
		default:
			if depth == 0 && ch != ' ' && ch != '\n' && ch != '\r' && ch != '\t' {
				panic("unexpected top-level controller data")
			}
		}
	}
	if depth != 0 || quoted {
		panic("incomplete controller definition")
	}
}

// bf.link requests each form once under the controller lock. Reuse the
// reader buffer across requests. The callback never enters the evaluator.
func readDefinition(c *kl.ControlFlow) {
	key := c.Get(1)
	if kl.IsSymbol(key) {
		name := kl.GetSymbol(key)
		if body, ok := controller.pending[name]; ok {
			delete(controller.pending, name)
			controller.reader.Reset(strings.NewReader(body))
			form, e := kl.NewSexpReader(&controller.reader, false).Read()
			if e != nil {
				panic(e)
			}
			c.Return(form)
			return
		}
	}
	c.Return(kl.Nil)
}

func startupCall(name string, args ...kl.Obj) kl.Obj {
	return callController(false, name, args...)
}
func shenCall(name string, args ...kl.Obj) kl.Obj {
	return callController(true, name, args...)
}
func callController(full bool, name string, args ...kl.Obj) kl.Obj {
	controller.Lock()
	defer controller.Unlock()
	vm := &controller.vm
	if !controller.started {
		loadControllerFile(startupFile)
		controller.started = true
	}
	if !controller.ready && (full || referenceKernel) {
		files, err := fs.Glob(controllerImage, "shen/generated/*.kl")
		if err != nil {
			panic(err)
		}
		controller.pending = make(map[string]string)
		for _, file := range files {
			if file != startupFile {
				loadControllerFile(file)
			}
		}
		if referenceKernel {
			checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("shen.initialise"))))
		} else {
			kl.InstallKernelFast()
		}
		controller.ready = true
	}
	if _, ok := controller.pending[name]; ok {
		link := kl.PrimFunc(kl.MakeSymbol("bf.link"))
		forms := kl.ListToSlice(checked(kl.Call(vm, link, kl.MakeSymbol(name), kl.MakeNative(readDefinition, 1), kl.Nil)))
		for _, form := range forms {
			checked(kl.Eval(vm, form))
		}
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
	return kl.GetSymbol(startupCall("bf.route", shenStrings(args)))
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
