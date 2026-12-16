package main

import "github.com/pyrex41/shen-go/kl"

func shenActiveImpl(override, project, global string, names []string) (string, string) {
	result := kl.ListToSlice(shenCall("bf.active-impl", kl.MakeString(override), kl.MakeString(project), kl.MakeString(global), shenStrings(names)))
	return kl.GetString(result[0]), kl.GetSymbol(result[1])
}

func kernelAction(current string, keys []string, wanted string) string {
	return kl.GetSymbol(shenCall("bf.select-kernel", kl.MakeString(current), shenStrings(keys), kl.MakeString(wanted)))
}

func installPlan(name, override string, spec *InstallSpec) (string, []string, []string) {
	data := listObjects([]kl.Obj{kl.MakeString(spec.Method), shenStrings(spec.Needs), kl.MakeString(spec.Package), kl.MakeString(spec.LuaVersion), kl.MakeString(spec.Version)})
	plan := kl.ListToSlice(shenCall("bf.install-plan", kl.MakeString(name), kl.MakeString(override), data))
	return kl.GetString(plan[0]), stringList(plan[1]), stringList(plan[2])
}

func launcherPlan(name, override string, defaults []string) []string {
	return stringList(shenCall("bf.launcher-plan", kl.MakeString(name), kl.MakeString(override), shenStrings(defaults)))
}

func missingLauncher(env string) string {
	return kl.GetString(shenCall("bf.missing-launcher", kl.MakeString(env)))
}

func registryPlatform(os string) string {
	return kl.GetString(shenCall("bf.registry-platform", kl.MakeString(os)))
}
