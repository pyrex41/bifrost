// Independent VM for emitted KLambda. No Shen source is loaded.
package main

import (
	"bytes"
	"fmt"
	"github.com/pyrex41/shen-go/kl"
	"os"
	"path/filepath"
)

func main() {
	vm := new(kl.ControlFlow)
	checked := func(v kl.Obj) kl.Obj {
		if kl.IsError(v) {
			panic(kl.ObjString(v))
		}
		return v
	}
	names := []string{"kernel.kl", "fib.kl"}
	probe := len(os.Args) == 3 && os.Args[2] == "kernel-probe"
	if probe {
		names[1] = "probe.kl"
	}
	controller := len(os.Args) == 3 && os.Args[2] == "controller"
	if controller {
		names = []string{"kernel.kl", "cli.kl", "install.kl", "report.kl", "normalize.kl", "judge.kl", "scope.kl", "matrix.kl", "markdown.kl"}
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(os.Args[1], name))
		if err != nil {
			panic(err)
		}
		forms, err := kl.ReadForms(bytes.NewReader(b))
		if err != nil {
			panic(err)
		}
		for _, f := range forms {
			checked(kl.Eval(vm, f))
		}
		if name == "kernel.kl" {
			checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("shen.initialise"))))
		}
	}
	if probe {
		return
	}
	if controller {
		probes, err := kl.ReadForms(bytes.NewBufferString(`
(bf.route (cons "bench" ()))
(bf.parity-policy ())
(bf.parity-policy (cons "same" (cons "same" ())))
(bf.parity-policy (cons "same" (cons "different" ())))
(bf.report.median (cons 8 (cons 2 (cons 5 ()))))
(hd (bf.judge "output" "ok" false (cons (cons "bad" (cons false ())) ())))
(hd (bf.judge "output" "ok" false (cons (cons "ok" (cons false ())) ())))
`))
		if err != nil {
			panic(err)
		}
		for _, form := range probes {
			value := checked(kl.Eval(vm, form))
			if kl.IsString(value) {
				fmt.Println(kl.GetString(value))
			} else {
				fmt.Println(kl.ObjString(value))
			}
		}
		return
	}
	v := checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("fib")), kl.MakeNumber(10)))
	fmt.Println(kl.GetNumber(v))
}
