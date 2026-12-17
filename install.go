package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pyrex41/shen-go/kl"
)

// runStep runs one install/build step with inherited stdio. A bare command
// (no path separator) is resolved via LookPath first, so Windows `npm`/
// `luarocks` resolve to npm.cmd/.bat which wrapExecutable then runs via cmd /c.
func runStep(argv []string, cwd string, env map[string]string) bool {
	argv = append([]string{}, argv...)
	if len(argv) > 0 && !strings.ContainsAny(argv[0], `/\`) {
		if resolved, err := exec.LookPath(argv[0]); err == nil {
			argv[0] = resolved
		}
	}
	suffix := ""
	if cwd != "" {
		suffix = "  (cwd=" + cwd + ")"
	}
	fmt.Fprintf(os.Stderr, "  $ %s%s\n", strings.Join(argv, " "), suffix)
	argv = wrapExecutable(argv)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr // build output to stderr
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return cmd.Run() == nil
}

// launcherKernelMatches checks the runtime kernel before reusing or accepting
// a launcher; an older LuaRocks release, or a build made for another kernel,
// can otherwise masquerade as the one wanted.
func launcherKernelMatches(cfg Adapter, bin string) bool {
	eval := cfg.Eval
	if len(eval) == 0 {
		eval = []string{"{bin}", "-e", "{expr}"}
	}
	cfg.Eval = eval
	argv := buildArgv(Impl{Cfg: cfg, Bin: bin}, aCase{Mode: "eval", Expr: "(version)"}, "")
	probe := runInvocation(argv, kernelProbeTimeout, false, "")
	// The version is the last line: a first boot may report compiling first.
	lines := strings.Split(normalize(probe.Out, nil), "\n")
	return probe.Rc == 0 && !probe.Timeout && strings.Trim(lines[len(lines)-1], `" `) == cfg.Kernel
}

// A first boot can compile the kernel.
const kernelProbeTimeout = 3 * time.Minute

func installDecision(result kl.Obj) int {
	fields := kl.ListToSlice(result)
	if msg := kl.GetString(fields[2]); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
	}
	if msg := kl.GetString(fields[1]); msg != "" {
		fmt.Println(msg)
	}
	return int(kl.GetNumber(fields[0]))
}

func installMatches(cfg Adapter, name, method, bin string, verify bool) bool {
	if bin == "" {
		return false
	}
	check := shenCall("bf.check-install", kl.MakeString(cfg.Kernel), kl.MakeString(name), kl.MakeString(method), controllerBool(verify))
	return check == kl.False || launcherKernelMatches(cfg, bin)
}

// cmdInstall installs a port via a legacy mutable backend. Reproducible use
// should prefer cmdEnv and the port-owned Nix flakes.
func cmdInstall(rest []string, a *Adapters) int {
	options, positional, parsed := commandFlags("bifrost install", rest)
	if !parsed {
		return 2
	}
	method := options["method"]
	git := options["git"]
	ref := options["ref"]
	force := options["force"] == "true"

	if len(positional) < 1 {
		fmt.Fprintln(os.Stderr, "bifrost install: need an impl name")
		return 2
	}
	fmt.Fprintln(os.Stderr, "bifrost: note: mutable install backends are a fallback; prefer `bifrost env PORT -- COMMAND`")
	name := positional[0]
	if !a.has(name) {
		fmt.Fprintf(os.Stderr, "bifrost: unknown impl %q (known: %s)\n", name, strings.Join(a.names(), ", "))
		return 2
	}
	cfg, err := a.effective(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bifrost: %s: %v\n", name, err)
		return 2
	}
	existing := a.resolveBin(name, cfg)
	current := !force && installMatches(cfg, name, "", existing, true)
	port, kernel := kl.MakeString(name), kl.MakeString(cfg.Kernel)
	code := installDecision(shenCall("bf.begin-install", port, kernel, kl.MakeString(cfg.Status), controllerBool(force), kl.MakeString(existing), controllerBool(current)))
	if code != -1 {
		return code
	}
	spec := cfg.Install
	if spec == nil {
		spec = &InstallSpec{}
	}
	plan := installPlan(name, method, spec)
	fields := kl.ListToSlice(plan)
	meth := kl.GetString(fields[0])
	lookup := kl.MakeNative(func(c *kl.ControlFlow) {
		tool := kl.GetString(c.Get(1))
		missing := ""
		if _, err := exec.LookPath(tool); err != nil {
			missing = strconv.Quote(tool)
		}
		c.Return(kl.MakeString(missing))
	}, 1)
	code = installDecision(shenCall("bf.check-backend", port, kl.MakeString(cfg.Env), plan, kl.MakeString(strconv.Quote(meth)), lookup))
	if code != -1 {
		return code
	}
	var ok bool
	if meth == "git-build" {
		ok = installGitBuild(name, cfg, spec, git, ref)
	} else {
		ok = runStep(stringList(fields[2]), "", nil)
	}
	installed := ""
	if ok {
		installed = a.resolveBin(name, cfg)
	}
	matches := installMatches(cfg, name, meth, installed, os.Getenv(kernelEnv) != "")
	return installDecision(shenCall("bf.finish-install", port, kl.MakeString(cfg.Env), kernel, controllerBool(ok), kl.MakeString(installed), controllerBool(matches)))
}

// installGitBuild clones (if absent) the port repo and runs its build recipe.
// Remote/ref overridable for forks via --git/--ref or $BIFROST_<IMPL>_GIT/_REF.
func installGitBuild(name string, cfg Adapter, spec *InstallSpec, git, ref string) bool {
	envKey := strings.ToUpper(cfg.Env)
	prefer := func(flag, key, def string) string {
		return kl.GetString(shenCall("bf.prefer", kl.MakeString(flag), kl.MakeString(os.Getenv(envKey+key)), kl.MakeString(def)))
	}
	git, ref = prefer(git, "_GIT", spec.Git), prefer(ref, "_REF", spec.Ref)
	repoDir := ""
	if cfg.Build != nil {
		repoDir = cfg.Build.Cwd
	}
	_, statErr := os.Stat(filepath.Join(repoDir, ".git"))
	existed := statErr == nil
	problem := shenCall("bf.git-problem", kl.MakeString(name), kl.MakeString(envKey), kl.MakeString(repoDir), kl.MakeString(git), kl.MakeString(ref), controllerBool(existed))
	if message := kl.GetString(problem); message != "" {
		fmt.Fprintln(os.Stderr, message)
		return false
	}
	steps := cfg.Build.Steps
	if len(steps) == 0 {
		steps = [][]string{cfg.Build.Argv}
	}
	commands := make([]kl.Obj, len(steps))
	for i, argv := range steps {
		commands[i] = shenStrings(argv)
	}
	plan := shenCall("bf.git-plan", kl.MakeString(repoDir), kl.MakeString(git), kl.MakeString(ref), controllerBool(existed), kl.MakeString(cfg.Build.Out), listObjects(commands))
	return runRecipe(plan)
}

// Only subprocess operations can run here. The controller holds the VM
// lock, so launcher discovery and version probes run outside this callback.
func runRecipe(plan kl.Obj) bool {
	io := kl.MakeNative(func(c *kl.ControlFlow) {
		fields := kl.ListToSlice(c.Get(1))
		argv := stringList(fields[2])
		switch kl.GetSymbol(fields[0]) {
		case "guard":
			c.Return(controllerBool(exec.Command(argv[0], argv[1:]...).Run() == nil))
		case "run":
			c.Return(controllerBool(runStep(argv, kl.GetString(fields[1]), nil)))
		default:
			panic("unknown recipe operation")
		}
	}, 1)
	return shenCall("bf.run-recipe", plan, io) == kl.True
}

func isCommitID(ref string) bool {
	return shenCall("bf.commit-id", kl.MakeString(ref), kl.MakeNumber(0)) == kl.True
}

// cmdBuild delegates to the Yggdrasil CLI to shake and build an artifact.
func cmdBuild(rest []string, a *Adapters) int {
	options, positional, parsed := commandFlags("bifrost build", rest)
	if !parsed {
		return 2
	}
	target := options["target"]
	run := options["run"] == "true"

	if len(positional) < 2 || target == "" {
		fmt.Fprintln(os.Stderr, "usage: bifrost build FILE OUTDIR --target T [--run]")
		return 2
	}
	file, outdir := positional[0], positional[1]
	sub := "build"
	if run {
		sub = "run"
	}
	args := []string{sub, file, outdir, "--target", target}

	if cli := resolveYggdrasil(); cli != nil {
		return runForeground(append(cli, args...), "")
	}
	fmt.Fprintln(os.Stderr, "bifrost: Yggdrasil CLI not found (install it on PATH or set $YGGDRASIL_BIN / $BIFROST_YGGDRASIL_DIR)")
	return 2
}

// runForeground runs argv with inherited stdio and returns its exit code.
func runForeground(argv []string, cwd string) int {
	argv = wrapExecutable(argv)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "bifrost:", err)
		return 2
	}
	return 0
}
