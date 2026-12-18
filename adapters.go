package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

// implOrder is the order ports appear in the matrix and in listings.
var implOrder = []string{
	"shen-cl", "shen-go", "shen-joy", "shen-erl", "shen-rust", "shen-lua", "ShenScript", "shen-scheme", "shen-julia", "shen-swift", "shen-truffle", "shen-c", "shen-jit", "shen-wasm", "shen-elisp",
}

// BuildRecipe is a port's source-build step (git-build install + yggdrasil host).
type BuildRecipe struct {
	Cwd   string     `json:"cwd"`
	Argv  []string   `json:"argv"`
	Steps [][]string `json:"steps"` // multi-step alternative to argv (run in order)
	Out   string     `json:"out"`
}

// InstallSpec is a port's install backend (asdf/mise style).
type InstallSpec struct {
	Method     string   `json:"method"`      // brew | npm | luarocks | git-build
	Package    string   `json:"package"`     // for brew/npm/luarocks
	Version    string   `json:"version"`     // optional pinned LuaRocks version
	LuaVersion string   `json:"lua_version"` // optional LuaRocks interpreter version
	Git        string   `json:"git"`         // for git-build (clone remote)
	Ref        string   `json:"ref"`         // optional branch/tag
	Needs      []string `json:"needs"`       // toolchain precheck
}

// Adapter declares how to drive one Shen port. Templates are argv lists with
// {bin}/{expr}/{file} placeholders. A null `version` (shen-lua) unmarshals to
// nil, signalling the (version) eval fallback.
type Adapter struct {
	ScriptFooter   string   `json:"script_footer"`
	Env            string   `json:"env"`
	DefaultPaths   []string `json:"default_paths"`
	Launcher       []string `json:"launcher"`
	LocalLauncher  string   `json:"local_launcher"`
	Eval           []string `json:"eval"`
	Script         []string `json:"script"`
	Version        []string `json:"version"`
	Repl           []string `json:"repl"`
	MatrixScript   []string `json:"matrix_script"`
	QuotedEval     bool     `json:"quoted_eval"`
	HushWritesFile bool     `json:"hush_writes_file"`
	Status         string   `json:"status"`
	Kernel         string   `json:"kernel"` // default, or the one SHEN_KERNEL selected
	// Kernels lists the other kernels the port still supports. Each value is
	// merged over the adapter when SHEN_KERNEL names it: {} when the port
	// reads SHEN_KERNEL itself, else the fields that differ.
	Kernels     map[string]json.RawMessage `json:"kernels"`
	Build       *BuildRecipe               `json:"build"`
	Install     *InstallSpec               `json:"install"`
	OSOverrides map[string]json.RawMessage `json:"os_overrides"`
}

// Adapters is the loaded registry plus the base dir relative paths resolve to.
type Adapters struct {
	raw     map[string]json.RawMessage // name -> raw adapter JSON (with overrides unapplied)
	baseDir string                     // dir relative default_paths resolve against
}

// Impl is a resolved, available port: its effective (OS-overridden) adapter and
// launcher path.
type Impl struct {
	Name string
	Cfg  Adapter
	Bin  string
}

// findAdaptersBytes resolves the adapters config: $BIFROST_ADAPTERS ->
// ./adapters.json -> embedded default. Returns (bytes, baseDir).
func findAdaptersBytes() ([]byte, string, error) {
	if env := os.Getenv("BIFROST_ADAPTERS"); env != "" {
		b, err := os.ReadFile(env)
		abs, _ := filepath.Abs(env)
		return b, filepath.Dir(abs), err
	}
	cwd, _ := os.Getwd()
	cwdCfg := filepath.Join(cwd, "adapters.json")
	if b, err := os.ReadFile(cwdCfg); err == nil {
		return b, cwd, nil
	}
	return embeddedAdapters, cwd, nil
}

// loadAdapters parses the registry, dropping "_"-prefixed comment keys.
func loadAdapters() (*Adapters, error) {
	b, base, err := findAdaptersBytes()
	if err != nil {
		return nil, err
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(b, &rawMap); err != nil {
		return nil, fmt.Errorf("parsing adapters.json: %w", err)
	}
	out := map[string]json.RawMessage{}
	for k, v := range rawMap {
		if !strings.HasPrefix(k, "_") {
			out[k] = v
		}
	}
	return &Adapters{raw: out, baseDir: base}, nil
}

func (a *Adapters) has(name string) bool { _, ok := a.raw[name]; return ok }

func (a *Adapters) names() []string { return orderedNames(a.raw) }

// Preserve the published order, then include locally configured ports.
func orderedNames[T any](ports map[string]T) []string {
	var names []string
	for _, n := range implOrder {
		if _, ok := ports[n]; ok {
			names = append(names, n)
		}
	}
	start := len(names)
	for name := range ports {
		if !slices.Contains(implOrder, name) {
			names = append(names, name)
		}
	}
	sort.Strings(names[start:])
	return names
}

// effective parses an adapter and shallow-merges its os_overrides for the
// current platform (runtime.GOOS mapped to the adapter schema's platform keys).
func (a *Adapters) effective(name string) (Adapter, error) {
	return a.effectiveForPlatform(name, platformKey())
}

// effectiveForPlatform is the platform-parameterised core (tested on any OS).
func (a *Adapters) effectiveForPlatform(name, platform string) (Adapter, error) {
	return a.effectiveForKernel(name, platform, os.Getenv(kernelEnv))
}
func (a *Adapters) effectiveForKernel(name, platform, want string) (Adapter, error) {
	var ad Adapter
	if err := json.Unmarshal(a.raw[name], &ad); err != nil {
		return ad, err
	}
	if ov, ok := ad.OSOverrides[platform]; ok {
		// Unmarshaling the override into the same struct overwrites exactly the
		// fields the override sets (a shallow merge).
		if err := json.Unmarshal(ov, &ad); err != nil {
			return ad, err
		}
	}
	return selectKernel(ad, want)
}

// kernelEnv chooses a kernel for every adapter. The ports' own builds and
// launchers read the same variable, and inherit it from Bifrost.
const kernelEnv = "SHEN_KERNEL"

// selectKernel applies the wanted kernel to an adapter. An adapter that cannot
// run it is returned unchanged with an error, so it is skipped rather than
// compared as something it is not.
func selectKernel(ad Adapter, want string) (Adapter, error) {
	keys := make([]string, 0, len(ad.Kernels))
	for key := range ad.Kernels {
		keys = append(keys, key)
	}
	switch kernelAction(ad.Kernel, keys, want) {
	case "keep":
		return ad, nil
	case "unsupported":
		sort.Strings(keys)
		return ad, &unsupportedKernelError{want, append([]string{ad.Kernel}, keys...)}
	case "merge":
	default:
		return ad, errors.New("invalid kernel action")
	}
	ov := ad.Kernels[want]
	// Decoding into the adapter merges nested objects such as install.
	if err := json.Unmarshal(ov, &ad); err != nil {
		return ad, err
	}
	// A bounded target names its kernel differently ("bounded-43.4-subset").
	var named struct{ Kernel string }
	if err := json.Unmarshal(ov, &named); err != nil {
		return ad, err
	}
	if named.Kernel == "" {
		ad.Kernel = want
	}
	return ad, nil
}

type unsupportedKernelError struct {
	want      string
	supported []string
}

func (e *unsupportedKernelError) Error() string {
	return fmt.Sprintf("does not support %s=%s (supports %s)", kernelEnv, e.want, strings.Join(e.supported, ", "))
}

// platformKey maps GOOS to the sys.platform keys used in os_overrides.
func platformKey() string {
	return registryPlatform(runtime.GOOS)
}

// resolveBin finds a port's launcher: $ENV override, then first existing
// default_path (relative paths against baseDir). For shen-lua, a validated
// `shen` on PATH is a final fallback for LuaRocks installs outside /usr/local.
// On Windows, extensionless candidates also match shen.exe/.cmd/.bat.
func (a *Adapters) resolveBin(name string, cfg Adapter) string {
	plan := launcherPlan(name, os.Getenv(cfg.Env), cfg.DefaultPaths)
	for len(plan) > 0 {
		source, candidate := plan[0], plan[1]
		plan = plan[2:]
		if source == "probe" {
			hit, err := exec.LookPath(candidate)
			if err != nil {
				continue
			}
			port := runInvocation([]string{hit, "-e", "(port)"}, 15*time.Second, false, "")
			if port.Rc != 0 || port.Timeout || port.Truncated || normalize(port.Out, nil) != "shen-lua" || (cfg.Kernel != "" && !launcherKernelMatches(cfg, hit)) {
				continue
			}
			candidate = hit
		} else if source == "registry" && !filepath.IsAbs(candidate) {
			candidate = filepath.Join(a.baseDir, candidate)
		}
		if hit := findExecutablePath(candidate); hit != "" {
			abs, _ := filepath.Abs(hit)
			return abs
		}
	}
	return ""
}

// discover returns the available impls (resolved launcher) and a skipped map
// (name -> reason). restrict, if non-nil, limits to those names.
func (a *Adapters) discover(restrict map[string]bool) (map[string]Impl, map[string]string) {
	available := map[string]Impl{}
	skipped := map[string]string{}
	for _, name := range a.names() {
		if restrict != nil && !restrict[name] {
			continue
		}
		cfg, err := a.effective(name)
		if err != nil {
			var unsupported *unsupportedKernelError
			if errors.As(err, &unsupported) {
				skipped[name] = err.Error()
			} else {
				skipped[name] = "adapter parse error: " + err.Error()
			}
			continue
		}
		bin := a.resolveBin(name, cfg)
		if bin == "" {
			skipped[name] = missingLauncher(cfg.Env)
		} else {
			available[name] = resolvedImpl(name, cfg, bin)
		}
	}
	return available, skipped
}

// resolveOne resolves a single named impl, or returns an error message.
func (a *Adapters) resolveOne(name string) (Impl, error) {
	if !a.has(name) {
		return Impl{}, fmt.Errorf("unknown impl %q (known: %s)", name, strings.Join(a.names(), ", "))
	}
	cfg, err := a.effective(name)
	if err != nil {
		return Impl{}, fmt.Errorf("%s: %w", name, err)
	}
	bin := a.resolveBin(name, cfg)
	if bin == "" {
		return Impl{}, fmt.Errorf("%s is not available; prefer: bifrost env %s -- bifrost <command>", name, name)
	}
	return resolvedImpl(name, cfg, bin), nil
}

// The Wasm CLI imports TypeScript. Resolve its own dependency independent
// of the caller's PATH and the cwd used for a matrix case.
func resolvedImpl(name string, cfg Adapter, bin string) Impl {
	if name == "shen-wasm" && len(cfg.Launcher) == 0 && filepath.Base(bin) == "shen-wasm-cli.mjs" {
		cli := filepath.Join(filepath.Dir(filepath.Dir(bin)), "node_modules", "tsx", "dist", "cli.mjs")
		if fileNonEmpty(cli) {
			cfg.Launcher = []string{"node", cli, "--stack-size=4000"}
		}
	}
	return Impl{Name: name, Cfg: cfg, Bin: bin}
}
