package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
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

// mustCheckKernel reports whether install verifies the launcher's kernel. A
// launcher built from an earlier release must not count as installed. The
// bounded target has no eval to ask.
func mustCheckKernel(cfg Adapter) bool {
	return cfg.Kernel != "" && !strings.HasPrefix(cfg.Kernel, "bounded-")
}

// cmdInstall installs a port via a legacy mutable backend. Reproducible use
// should prefer cmdEnv and the port-owned Nix flakes.
func cmdInstall(rest []string, a *Adapters) int {
	fs := newFlagSet("bifrost install")
	method := fs.String("method", "", "override install method (brew/npm/luarocks/git-build)")
	git := fs.String("git", "", "git remote to build from (git-build; for forks)")
	ref := fs.String("ref", "", "git branch/tag to build (git-build)")
	force := fs.Bool("force", false, "reinstall even if present; allow experimental")
	if err := fs.Parse(reorderArgs(rest, "method", "git", "ref")); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "bifrost install: need an impl name")
		return 2
	}
	fmt.Fprintln(os.Stderr, "bifrost: note: mutable install backends are a fallback; prefer `bifrost env PORT -- COMMAND`")
	name := fs.Arg(0)
	if !a.has(name) {
		fmt.Fprintf(os.Stderr, "bifrost: unknown impl %q (known: %s)\n", name, strings.Join(a.names(), ", "))
		return 2
	}
	cfg, err := a.effective(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bifrost: %s: %v\n", name, err)
		return 2
	}
	if existing := a.resolveBin(name, cfg); existing != "" && !*force {
		current := !mustCheckKernel(cfg) || launcherKernelMatches(cfg, existing)
		if current {
			fmt.Printf("%s is already installed (%s). Use --force to reinstall.\n", name, existing)
			return 0
		}
		fmt.Fprintf(os.Stderr, "bifrost: existing %s launcher at %s is not kernel %s; installing one\n", name, existing, cfg.Kernel)
	}
	if cfg.Status == "experimental" && !*force {
		fmt.Fprintf(os.Stderr, "bifrost: %s is experimental and may not boot. Re-run with --force to try anyway.\n", name)
		return 2
	}
	spec := cfg.Install
	if spec == nil {
		spec = &InstallSpec{}
	}
	meth := *method
	if meth == "" {
		meth = spec.Method
	}
	if meth == "" {
		env := cfg.Env
		if env == "" {
			env = "BIFROST_?"
		}
		fmt.Fprintf(os.Stderr, "bifrost: no install method known for %s. Build it manually and point $%s at the launcher.\n", name, env)
		return 2
	}
	// The adapter's `needs` list describes its DEFAULT method; when --method
	// overrides it, precheck the chosen backend's own tool instead.
	needs := spec.Needs
	if meth != spec.Method {
		needs = map[string][]string{
			"brew": {"brew"}, "npm": {"npm"}, "luarocks": {"luarocks"}, "git-build": {"git"},
		}[meth]
	}
	for _, tool := range needs {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Fprintf(os.Stderr, "bifrost: %s needs %q on PATH to install via %s. Install %q first.\n", name, tool, meth, tool)
			return 2
		}
	}

	fmt.Printf("installing %s via %s ...\n", name, meth)
	ok := false
	pkg := spec.Package
	if pkg == "" {
		pkg = name
	}
	switch meth {
	case "brew":
		ok = runStep([]string{"brew", "install", pkg}, "", nil)
	case "npm":
		ok = runStep([]string{"npm", "install", "-g", pkg}, "", nil)
	case "luarocks":
		argv := []string{"luarocks"}
		if spec.LuaVersion != "" {
			argv = append(argv, "--lua-version="+spec.LuaVersion)
		}
		argv = append(argv, "install", pkg)
		if spec.Version != "" {
			argv = append(argv, spec.Version)
		}
		ok = runStep(argv, "", nil)
	case "git-build":
		ok = installGitBuild(name, cfg, spec, *git, *ref)
	default:
		fmt.Fprintf(os.Stderr, "bifrost: unknown install method %q\n", meth)
		return 2
	}
	if !ok {
		fmt.Fprintf(os.Stderr, "bifrost: install of %s failed.\n", name)
		return 1
	}
	installed := a.resolveBin(name, cfg)
	if installed == "" {
		env := cfg.Env
		if env == "" {
			env = "BIFROST_?"
		}
		fmt.Fprintf(os.Stderr, "bifrost: %s installed but launcher still not found; set $%s to its path.\n", name, env)
		return 1
	}
	held := meth == "git-build" || name == "shen-lua" || os.Getenv(kernelEnv) != ""
	if held && mustCheckKernel(cfg) && !launcherKernelMatches(cfg, installed) {
		fmt.Fprintf(os.Stderr, "bifrost: %s installed at %s but does not report kernel %s; set $%s to the current launcher.\n", name, installed, cfg.Kernel, cfg.Env)
		return 1
	}
	fmt.Printf("installed %s -> %s\n", name, installed)
	return 0
}

// installGitBuild clones (if absent) the port repo and runs its build recipe.
// Remote/ref overridable for forks via --git/--ref or $BIFROST_<IMPL>_GIT/_REF.
func installGitBuild(name string, cfg Adapter, spec *InstallSpec, git, ref string) bool {
	envKey := strings.ToUpper(cfg.Env)
	if git == "" {
		git = os.Getenv(envKey + "_GIT")
	}
	if git == "" {
		git = spec.Git
	}
	if ref == "" {
		ref = os.Getenv(envKey + "_REF")
	}
	if ref == "" {
		ref = spec.Ref
	}
	if cfg.Build == nil || cfg.Build.Cwd == "" {
		fmt.Fprintf(os.Stderr, "bifrost: %s has no git-build recipe in adapters.json\n", name)
		return false
	}
	repoDir := cfg.Build.Cwd
	_, statErr := os.Stat(filepath.Join(repoDir, ".git"))
	existed := statErr == nil
	if !existed {
		if git == "" {
			fmt.Fprintf(os.Stderr, "bifrost: %s not cloned at %s and no git remote known (pass --git URL or set %s_GIT)\n", name, repoDir, envKey)
			return false
		}
		if !runStep([]string{"git", "clone", git, repoDir}, "", nil) {
			return false
		}
	}
	if ref != "" {
		// A clone made before the pinned tag existed does not have it yet:
		// fetch before the checkout so moving a pin in adapters.json works on
		// an existing sibling checkout, not only on a fresh clone.
		if existed && !runStep([]string{"git", "-C", repoDir, "fetch", "--tags", "--quiet", "origin"}, "", nil) {
			return false
		}
		// A pinned commit may be absent from the checkout's origin: the pin is
		// in another repository (shen-cl's kernels), or only on a pull request.
		if isCommitID(ref) && git != "" && !hasCommit(repoDir, ref) &&
			!runStep([]string{"git", "-C", repoDir, "fetch", "--quiet", git, ref}, "", nil) {
			return false
		}
		if !runStep([]string{"git", "-C", repoDir, "checkout", ref}, "", nil) {
			return false
		}
	}
	steps := cfg.Build.Steps
	if len(steps) == 0 {
		steps = [][]string{cfg.Build.Argv}
	}
	for _, step := range steps {
		argv := make([]string, len(step))
		for i, x := range step {
			argv[i] = subTokens(x, map[string]string{"{out}": cfg.Build.Out})
		}
		if !runStep(argv, repoDir, nil) {
			return false
		}
	}
	return true
}

// isCommitID reports whether ref is a full commit ID rather than a name.
func isCommitID(ref string) bool {
	if len(ref) != 40 {
		return false
	}
	_, err := hex.DecodeString(ref)
	return err == nil
}

func hasCommit(repoDir, id string) bool {
	return exec.Command("git", "-C", repoDir, "cat-file", "-e", id+"^{commit}").Run() == nil
}

// cmdBuild delegates to the Yggdrasil CLI to shake and build an artifact.
func cmdBuild(rest []string, a *Adapters) int {
	fs := newFlagSet("bifrost build")
	target := fs.String("target", "", "yggdrasil target (lisp/lua/go/rust/js/julia)")
	run := fs.Bool("run", false, "run the artifact after building")
	if err := fs.Parse(reorderArgs(rest, "target")); err != nil {
		return 2
	}
	if fs.NArg() < 2 || *target == "" {
		fmt.Fprintln(os.Stderr, "usage: bifrost build FILE OUTDIR --target T [--run]")
		return 2
	}
	file, outdir := fs.Arg(0), fs.Arg(1)
	sub := "build"
	if *run {
		sub = "run"
	}
	args := []string{sub, file, outdir, "--target", *target}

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
