// Independent VM for the emitted Fibonacci slice. No Shen source is loaded.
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
	for _, name := range []string{"kernel.kl", "fib.kl"} {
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
			kl.InstallKernelFast()
			checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("shen.initialise"))))
		}
	}
	v := checked(kl.Call(vm, kl.PrimFunc(kl.MakeSymbol("fib")), kl.MakeNumber(10)))
	fmt.Println(kl.GetNumber(v))
}
