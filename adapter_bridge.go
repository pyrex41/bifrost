package main

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/pyrex41/shen-go/kl"
)

// shenAtom decodes a result from the policy VM. Policy values are deliberately
// restricted to strings and symbols, so no executable source crosses this
// boundary.
func shenAtom(v kl.Obj) string {
	if kl.IsSymbol(v) {
		return kl.GetSymbol(v)
	}
	if kl.IsString(v) {
		return kl.GetString(v)
	}
	return kl.ObjString(v)
}

func shenActiveImpl(override, project, global string, names []string) (string, string) {
	result := kl.ListToSlice(shenCall("bf.active-impl", kl.MakeString(override), kl.MakeString(project), kl.MakeString(global), shenSymbols(names)))
	if len(result) != 2 {
		panic(fmt.Sprintf("Shen controller: bf.active-impl returned %d values", len(result)))
	}
	return shenAtom(result[0]), shenAtom(result[1])
}

func shenSymbols(values []string) kl.Obj {
	result := kl.Nil
	for i := len(values) - 1; i >= 0; i-- {
		result = kl.Cons(kl.MakeSymbol(values[i]), result)
	}
	return result
}

// shenKernelPolicy validates a requested kernel using the same policy used by
// the Shen controller. Go still performs the typed adapter merge because the
// registry's nested JSON values are an OS boundary.
func shenKernelPolicy(current string, kernels map[string]json.RawMessage, wanted string) error {
	pairs := kl.Cons(kl.Cons(kl.MakeSymbol("kernel"), kl.Cons(kl.MakeString(current), kl.Nil)), kl.Nil)
	keys := make([]string, 0, len(kernels))
	for key := range kernels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	values := kl.Nil
	for i := len(keys) - 1; i >= 0; i-- {
		values = kl.Cons(kl.MakeString(keys[i]), values)
	}
	pairs = kl.Cons(kl.Cons(kl.MakeSymbol("kernels"), kl.Cons(values, kl.Nil)), pairs)
	result := kl.ListToSlice(shenCall("bf.select-kernel", pairs, kl.MakeString(wanted)))
	if len(result) == 0 || shenAtom(result[0]) == "ok" {
		return nil
	}
	return &unsupportedKernelError{want: wanted, supported: append([]string{current}, keys...)}
}

func shenInstallMethod(override string, spec *InstallSpec) string {
	if spec == nil {
		spec = &InstallSpec{}
	}
	pairs := listObjects([]kl.Obj{listObjects([]kl.Obj{kl.MakeSymbol("method"), kl.MakeString(spec.Method)})})
	result := shenCall("bf.install-method", kl.MakeString(override), pairs)
	return shenAtom(result)
}

func shenInstallNeeds(method string, spec *InstallSpec) []string {
	if spec == nil {
		spec = &InstallSpec{}
	}
	needs := kl.Nil
	for i := len(spec.Needs) - 1; i >= 0; i-- {
		needs = kl.Cons(kl.MakeSymbol(spec.Needs[i]), needs)
	}
	pairs := kl.Cons(kl.Cons(kl.MakeSymbol("method"), kl.Cons(kl.MakeString(spec.Method), kl.Nil)),
		kl.Cons(kl.Cons(kl.MakeSymbol("needs"), kl.Cons(needs, kl.Nil)), kl.Nil))
	values := kl.ListToSlice(shenCall("bf.install-needs", kl.MakeString(method), pairs))
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, shenAtom(value))
	}
	return result
}
