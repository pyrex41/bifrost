package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestShenLuaPathFallbackValidatesPortAndKernel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX launcher scripts")
	}
	tmp := t.TempDir()
	launcher := filepath.Join(tmp, "shen")
	t.Setenv("PATH", tmp+string(os.PathListSeparator)+os.Getenv("PATH"))
	a := &Adapters{baseDir: tmp}
	cfg := Adapter{Kernel: "42.2"}
	for _, tc := range []struct {
		port, kernel, want string
	}{
		{"shen-lua", "42.2", launcher},
		{"shen-go", "42.2", ""},
		{"shen-lua", "42", ""},
	} {
		script := "#!/bin/sh\ncase \"$2\" in\n  '(port)') printf '%s\\n' '" + tc.port + "' ;;\n  '(version)') printf '%s\\n' '" + tc.kernel + "' ;;\nesac\n"
		if err := os.WriteFile(launcher, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := a.resolveBin("shen-lua", cfg); got != tc.want {
			t.Errorf("port=%s kernel=%s: launcher = %q, want %q", tc.port, tc.kernel, got, tc.want)
		}
	}
}

func TestWrapExecutableWindows(t *testing.T) {
	cases := []struct {
		argv []string
		win  bool
		want []string
	}{
		{[]string{`C:\p\shen.cmd`, "eval"}, true, []string{"cmd", "/c", `C:\p\shen.cmd`, "eval"}},
		{[]string{`C:\p\x.bat`}, true, []string{"cmd", "/c", `C:\p\x.bat`}},
		{[]string{"builders/lisp/build.sh", "a"}, true, []string{"sh", "builders/lisp/build.sh", "a"}},
		{[]string{`C:\p\shen.exe`, "eval"}, true, []string{`C:\p\shen.exe`, "eval"}},
		{[]string{"/bin/shen", "eval"}, false, []string{"/bin/shen", "eval"}},
		{[]string{"x/build.sh"}, false, []string{"x/build.sh"}},
	}
	for _, c := range cases {
		got := wrapExecutableFor(c.argv, c.win)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("wrapExecutableFor(%v, win=%v) = %v, want %v", c.argv, c.win, got, c.want)
		}
	}
}

func TestFindExecutableWindowsExtension(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "shen.exe"), []byte("MZ"), 0o644)
	base := filepath.Join(dir, "shen")
	if got := findExecutableFor(base, true, []string{".exe", ".cmd"}); got != base+".exe" {
		t.Errorf("windows ext probe = %q, want %q", got, base+".exe")
	}
	if got := findExecutableFor(base, false, []string{".exe"}); got != "" {
		t.Errorf("posix must not invent .exe, got %q", got)
	}
}

func TestFindExecutableExactAndMissing(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "host")
	os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755)
	if got := findExecutableFor(f, false, nil); got != f {
		t.Errorf("exact = %q, want %q", got, f)
	}
	if got := findExecutableFor(filepath.Join(dir, "nope"), true, []string{".exe"}); got != "" {
		t.Errorf("missing = %q, want empty", got)
	}
}

func TestExitThreeIsCapabilitySkip(t *testing.T) {
	got := resultFromInvocation(
		runResult{Rc: 3, Out: "SKIP: cannot-reach=eval\n"}, nil)
	if got.Status != "SKIP" || got.Rc != 3 {
		t.Fatalf("exit 3 result = %#v, want capability SKIP", got)
	}
}

func TestUserConfigDir(t *testing.T) {
	win := userConfigDirFor("windows", func(k string) string {
		if k == "APPDATA" {
			return `C:\Users\me\AppData\Roaming`
		}
		return ""
	}, `C:\Users\me`)
	if !strings.HasPrefix(win, `C:\Users\me\AppData\Roaming`) || !strings.HasSuffix(win, "bifrost") {
		t.Errorf("windows config dir = %q", win)
	}
	winFallback := userConfigDirFor("windows", func(string) string { return "" }, "/home/me")
	if !strings.Contains(winFallback, "AppData") {
		t.Errorf("windows fallback = %q", winFallback)
	}
	lin := userConfigDirFor("linux", func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return "/x"
		}
		return ""
	}, "/home/me")
	if lin != filepath.Join("/x", "bifrost") {
		t.Errorf("linux XDG = %q", lin)
	}
	def := userConfigDirFor("darwin", func(string) string { return "" }, "/home/me")
	if def != filepath.Join("/home/me", ".config", "bifrost") {
		t.Errorf("posix default = %q", def)
	}
}

func TestOSOverridesMerge(t *testing.T) {
	raw := json.RawMessage(`{
		"eval": ["a"],
		"default_paths": ["p"],
		"os_overrides": {"win32": {"eval": ["b"], "launcher": ["luajit"]}}
	}`)
	a := &Adapters{raw: map[string]json.RawMessage{"x": raw}}
	win, err := a.effectiveForPlatform("x", "win32")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(win.Eval, []string{"b"}) {
		t.Errorf("eval override = %v, want [b]", win.Eval)
	}
	if !reflect.DeepEqual(win.Launcher, []string{"luajit"}) {
		t.Errorf("launcher added = %v, want [luajit]", win.Launcher)
	}
	if !reflect.DeepEqual(win.DefaultPaths, []string{"p"}) {
		t.Errorf("default_paths untouched = %v, want [p]", win.DefaultPaths)
	}
	lin, _ := a.effectiveForPlatform("x", "linux")
	if !reflect.DeepEqual(lin.Eval, []string{"a"}) {
		t.Errorf("other platform no override = %v, want [a]", lin.Eval)
	}
}

func TestLauncherPrefixIsAppliedOnce(t *testing.T) {
	cfg := Adapter{Launcher: []string{"node"}}
	if got := launcherArgv(cfg, []string{"/tmp/shen.js", "eval"}); !reflect.DeepEqual(got, []string{"node", "/tmp/shen.js", "eval"}) {
		t.Fatalf("launcher prefix = %v", got)
	}
	if got := launcherArgv(cfg, []string{"node", "/tmp/shen.js"}); !reflect.DeepEqual(got, []string{"node", "/tmp/shen.js"}) {
		t.Fatalf("duplicate launcher prefix = %v", got)
	}
}

func TestShenTruffleAdapter(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effectiveForPlatform("shen-truffle", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "BIFROST_SHEN_TRUFFLE" || cfg.Kernel != "43.7" || cfg.Status != "production" {
		t.Fatalf("unexpected shen-truffle adapter: %#v", cfg)
	}
	got := buildArgv(Impl{Name: "shen-truffle", Cfg: cfg, Bin: "/tmp/shen-truffle"}, aCase{Mode: "eval", Expr: "(+ 1 2)"}, "")
	want := []string{"/tmp/shen-truffle", "eval", "-e", "(+ 1 2)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("shen-truffle eval argv = %v, want %v", got, want)
	}
}

func TestDefaultSuiteCwdIsCheckout(t *testing.T) {
	s := defaultSuite()
	cleanup, err := s.preparePrograms()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if s.DefaultCwd == "" {
		t.Fatal("default suite cwd must not be empty")
	}
	probe := filepath.Join(s.DefaultCwd, "programs", "load-echo-probe.shen")
	if _, err := os.Stat(probe); err != nil {
		t.Fatalf("load-echo probe missing at %s: %v", probe, err)
	}
	cases, err := s.loadCases(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cases {
		if c.Name == "load-toplevel-echo" {
			found = true
			if c.Cwd != "." {
				t.Fatalf("load-toplevel-echo cwd = %q, want .", c.Cwd)
			}
			if got := s.cwdFor(c); got != s.DefaultCwd && got != s.Root {
				absRoot, _ := filepath.Abs(s.Root)
				if got != absRoot {
					t.Fatalf("cwdFor(load-toplevel-echo) = %q, want embedded root %q", got, s.DefaultCwd)
				}
			}
		}
	}
	if !found {
		t.Fatal("load-toplevel-echo missing from default suite")
	}
}

func TestShenRustAdapter(t *testing.T) {
	if deployTargets()["rust"] != "shen-rust" {
		t.Fatalf("rust shake target maps to %q", deployTargets()["rust"])
	}
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effectiveForPlatform("shen-rust", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "BIFROST_SHEN_RUST" || cfg.Kernel != "43.7" || cfg.Status != "production" {
		t.Fatalf("unexpected shen-rust adapter: %#v", cfg)
	}
	if len(cfg.DefaultPaths) != 1 || cfg.DefaultPaths[0] != "../shen-rust/target/release/shen-rust" {
		t.Fatalf("shen-rust default_paths = %v", cfg.DefaultPaths)
	}
	if cfg.Build == nil || !reflect.DeepEqual(cfg.Build.Argv, []string{"cargo", "build", "--release", "--bin", "shen-rust"}) {
		t.Fatalf("shen-rust build must keep default features, argv = %#v", cfg.Build)
	}
	for _, argv := range [][]string{cfg.Eval, cfg.Script, cfg.Repl} {
		for _, arg := range argv {
			if arg == "-q" {
				t.Fatalf("shen-rust argv %v passes -q", argv)
			}
		}
	}
	if cfg.Install == nil || cfg.Install.Method != "git-build" || cfg.Install.Ref != "80945822b903c014a0f3b79512d57e60d430f831" ||
		cfg.Install.Git != "https://github.com/pyrex41/shen-rust" {
		t.Fatalf("unexpected shen-rust install: %#v", cfg.Install)
	}
}

func TestShenJitAdapter(t *testing.T) {
	if deployTargets()["jit"] != "shen-jit" {
		t.Fatalf("jit shake target maps to %q", deployTargets()["jit"])
	}
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effectiveForPlatform("shen-jit", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "BIFROST_SHEN_JIT" || cfg.Kernel != "43.7" || cfg.Status != "production" {
		t.Fatalf("unexpected shen-jit adapter: %#v", cfg)
	}
	if len(cfg.DefaultPaths) != 1 || cfg.DefaultPaths[0] != "../shen-jit/build/shen-jit" {
		t.Fatalf("shen-jit default_paths = %v", cfg.DefaultPaths)
	}
	// Its pr is the kernel's, so -q silences files too; Bifrost must not pass it.
	if cfg.HushWritesFile {
		t.Fatal("shen-jit uses the kernel's pr: hush_writes_file must be false")
	}
	for _, argv := range [][]string{cfg.Eval, cfg.Script, cfg.Repl} {
		for _, arg := range argv {
			if arg == "-q" {
				t.Fatalf("shen-jit argv %v passes -q", argv)
			}
		}
	}
	if cfg.Install == nil || cfg.Install.Method != "git-build" || cfg.Install.Ref != "7a33824e4aacdc95889ac234cf9242adbb3da524" ||
		cfg.Install.Git != "https://github.com/tizoc/shen-jit" {
		t.Fatalf("unexpected shen-jit install: %#v", cfg.Install)
	}
}

func TestShenCAdapter(t *testing.T) {
	if deployTargets()["c"] != "shen-c" {
		t.Fatalf("c shake target maps to %q", deployTargets()["c"])
	}
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effectiveForPlatform("shen-c", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "BIFROST_SHEN_C" || cfg.Status != "experimental" || cfg.Kernel != "43.7" {
		t.Fatalf("unexpected shen-c adapter: %#v", cfg)
	}
	if len(cfg.DefaultPaths) != 1 || cfg.DefaultPaths[0] != "../shen-c/bin/shen-c" {
		t.Fatalf("shen-c default_paths = %v, want [../shen-c/bin/shen-c] only", cfg.DefaultPaths)
	}
	impl := Impl{Name: "shen-c", Cfg: cfg, Bin: "/tmp/shen-c"}
	evalGot := buildArgv(impl, aCase{Mode: "eval", Expr: "(+ 1 2)"}, "")
	evalWant := []string{"/tmp/shen-c", "eval", "-e", "(+ 1 2)"}
	if !reflect.DeepEqual(evalGot, evalWant) {
		t.Fatalf("shen-c eval argv = %v, want %v", evalGot, evalWant)
	}
	scriptPath := filepath.Join(t.TempDir(), "p.shen")
	scriptGot := buildArgv(impl, aCase{Mode: "script", Program: scriptPath}, "")
	scriptWant := []string{"/tmp/shen-c", "script", scriptPath}
	if !reflect.DeepEqual(scriptGot, scriptWant) {
		t.Fatalf("shen-c script argv = %v, want %v", scriptGot, scriptWant)
	}
	versionGot := buildArgv(impl, aCase{Mode: "version"}, "")
	versionWant := []string{"/tmp/shen-c", "eval", "-e", "(version)"}
	if !reflect.DeepEqual(versionGot, versionWant) {
		t.Fatalf("shen-c version argv = %v, want %v", versionGot, versionWant)
	}
	replGot := buildArgv(impl, aCase{Mode: "repl-eof"}, "")
	replWant := []string{"/tmp/shen-c"}
	if !reflect.DeepEqual(replGot, replWant) {
		t.Fatalf("shen-c repl argv = %v, want %v", replGot, replWant)
	}
	if cfg.Install == nil || cfg.Install.Ref != "d64801e838a05e895365d330b85a666834e900da" || strings.Contains(strings.Join(cfg.Install.Needs, " "), "pkg-config") {
		t.Fatalf("unexpected native RC install recipe: %#v", cfg.Install)
	}
	found := false
	for _, name := range implOrder {
		if name == "shen-c" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("implOrder omits shen-c")
	}
}

func TestAvailableForCaseKernelSplit(t *testing.T) {
	available := map[string]Impl{
		"shen-go": {Name: "shen-go", Cfg: Adapter{Kernel: "41.2"}},
		"shen-c":  {Name: "shen-c", Cfg: Adapter{Kernel: "42"}},
	}
	got := availableForCase(aCase{Kernels: []string{"41.2"}}, available)
	if len(got) != 1 || got["shen-go"].Name != "shen-go" {
		t.Fatalf("41.2 filter = %#v", got)
	}
	got42 := availableForCase(aCase{Kernels: []string{"42"}}, available)
	if len(got42) != 1 || got42["shen-c"].Name == "" {
		t.Fatalf("42 filter = %#v", got42)
	}
	if adapterKernel(Impl{Cfg: Adapter{}}) != "41.2" {
		t.Fatal("missing kernel should default to 41.2")
	}
}

func TestShenErlAdapter(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effectiveForPlatform("shen-erl", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "BIFROST_SHEN_ERL" || cfg.Status != "production" {
		t.Fatalf("unexpected shen-erl adapter: %#v", cfg)
	}
	got := buildArgv(Impl{Name: "shen-erl", Cfg: cfg, Bin: "/tmp/shen-erl"}, aCase{Mode: "eval", Expr: "(+ 1 2)"}, "")
	want := []string{"/tmp/shen-erl", "eval", "-e", "(+ 1 2)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("shen-erl eval argv = %v, want %v", got, want)
	}
	if deployTargets()["erlang"] != "shen-erl" {
		t.Fatalf("erlang shake target maps to %q", deployTargets()["erlang"])
	}
}

func TestNormalizeStripsChatter(t *testing.T) {
	in := "(fn foo)\nhello\nrun time: 0.1 secs\n0\n"
	if got := normalize(in, nil); got != "hello" {
		t.Errorf("normalize = %q, want %q", got, "hello")
	}
	// suite-supplied prefix
	if got := normalize("banner line\nreal\n", []string{"banner"}); got != "real" {
		t.Errorf("prefix strip = %q", got)
	}
	// trailing boolean echo (shen-lua)
	if got := normalize("4/4 passed\nALL PASS\ntrue\n", nil); got != "4/4 passed\nALL PASS" {
		t.Errorf("trailing echo = %q", got)
	}
}

func TestReorderArgs(t *testing.T) {
	// Flags placed after positionals must be pulled ahead (Go's flag package
	// stops at the first non-flag token), with value-flag values kept attached.
	got := reorderArgs([]string{"prog.shen", "--impl", "shen-go", "--raw"}, "impl", "e", "expr")
	want := []string{"--impl", "shen-go", "--raw", "prog.shen"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reorderArgs = %v, want %v", got, want)
	}
	// `--` ends flag processing; the rest are positional.
	got2 := reorderArgs([]string{"--impl", "x", "--", "--not-a-flag"}, "impl")
	want2 := []string{"--impl", "x", "--not-a-flag"}
	if !reflect.DeepEqual(got2, want2) {
		t.Errorf("reorderArgs(--) = %v, want %v", got2, want2)
	}
}

func TestRouterRecognisesSubcommands(t *testing.T) {
	for _, v := range []string{"run", "eval", "repl", "impls", "use", "env", "install", "build"} {
		if route([]string{v}) == "matrix" {
			t.Errorf("subcommand %q not recognised", v)
		}
	}
	if route([]string{"--list"}) != "matrix" || route([]string{"--suite"}) != "matrix" {
		t.Error("test-matrix flags must not be treated as subcommands")
	}
}

func TestParseKernelVersion(t *testing.T) {
	for _, tc := range []struct {
		out, want string
		ok        bool
	}{
		{"42.2 (port (\"Julia\" \"shen-julia\") implementation (\"1.13.1\" \"0.1\"))\n\n", "42.2", true},
		{"42.2 (port (\"Common Lisp\" \"3.0.3\") implementation (\"SBCL\" \"2.6.7\"))\n", "42.2", true},
		{"42.2\n", "42.2", true},
		{"\"42.2\"\n", "42.2", true},
		{"42\n", "42", true},
		{"Shen-C 0.2.3\n", "", false},
		{"", "", false},
	} {
		got, ok := parseKernelVersion(tc.out)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseKernelVersion(%q) = %q, %v; want %q, %v", tc.out, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeDropsRunTimeBannerBlankAndJVMNotice(t *testing.T) {
	julia := "\"PROBE\"\n42\n(fn p)\n\nrun time: 2.88 secs\nloaded\n"
	lua := "\"PROBE\"\n42\n(fn p)\nloaded\n"
	if a, b := normalize(julia, nil), normalize(lua, nil); a != b {
		t.Fatalf("run-time banner blank line not dropped: %q vs %q", a, b)
	}
	jvm := "Picked up JAVA_TOOL_OPTIONS: -Dfoo=bar\n42\n"
	if got := normalize(jvm, nil); got != "42" {
		t.Fatalf("JVM notice not stripped: %q", got)
	}
}

func TestCapabilitySkipMarker(t *testing.T) {
	r := resultFromInvocation(runResult{Out: "BIFROST-SKIP: namespaces extension not booted\n"}, nil)
	if r.Status != "SKIP" {
		t.Fatalf("status = %q, want SKIP", r.Status)
	}
	r = resultFromInvocation(runResult{Out: "[42 2]\n"}, nil)
	if r.Status != "" {
		t.Fatalf("status = %q, want unset", r.Status)
	}
}

func TestKnownDivergenceTablePinsBuckets(t *testing.T) {
	c := aCase{Expect: "agreement", KnownDivergence: "x", Table: map[string]string{"a": "1", "b": "2"}}
	mk := func(norms map[string]string) map[string]*implResult {
		m := map[string]*implResult{}
		for n, v := range norms {
			m[n] = &implResult{Norm: v}
		}
		return m
	}
	for _, tc := range []struct {
		norms map[string]string
		want  string
	}{
		{map[string]string{"a": "1", "b": "2"}, "DIVERGE"},
		{map[string]string{"a": "1", "b": "2", "c": "3"}, "DIVERGE"},
		{map[string]string{"a": "2", "b": "2"}, "FAIL"},
		{map[string]string{"a": "1", "b": "1"}, "FAIL"},
		{map[string]string{"a": "1"}, "PASS"},
	} {
		if got := judgeCase(c, mk(tc.norms)).Verdict; got != tc.want {
			t.Errorf("%v: verdict %s, want %s", tc.norms, got, tc.want)
		}
	}
}

// The shaker refuses a host on another kernel, so a parity case limited to 43.2
// must not run one and report its refusal as a failure.
func TestYggdrasilParityHonoursKernels(t *testing.T) {
	t.Setenv("BIFROST_PARITY_USER_KL", "")
	cfg := Adapter{Kernel: "43.1"}
	c := aCase{Name: "t", Expect: "yggdrasil-parity", Kernels: []string{"43.2"}}
	res := runYggdrasilParity(c, map[string]Impl{"old-port": {Cfg: cfg}}, false)
	if res.Verdict != "PASS" || !strings.Contains(res.Detail, "no matching kernels") {
		t.Fatalf("a 43.1 host was not filtered out: %+v", res)
	}
}

// Every adapter has a row in the hush table, as one without is a FAIL.
func TestHushTableCoversEveryAdapter(t *testing.T) {
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("cases/divergences.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []aCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var table map[string]string
	for _, c := range file.Cases {
		if c.Name == "hush-file-write" {
			table = c.Table
		}
	}
	if table == nil {
		t.Fatal("hush-file-write case is gone")
	}
	for _, n := range implOrder {
		if _, err := a.effectiveForPlatform(n, "darwin"); err != nil {
			continue
		}
		if _, ok := table[n]; !ok {
			t.Errorf("%s has no row in the hush table", n)
		}
	}
}

func TestWasmMatrixTransport(t *testing.T) {
	raw := "first\nloaded\nbifrost.end\nbifrost.end\n"
	got := matrixObservation(runResult{Out: raw}, true, false, nil)
	if got.Raw != raw || got.Norm != "first\nloaded\nbifrost.end" {
		t.Fatal(got)
	}
	got = matrixObservation(runResult{Out: "broken"}, true, false, nil)
	if got.ProtocolError == "" || got.Timeout {
		t.Fatal(got)
	}
	for _, quoted := range []bool{false, true} {
		got = matrixObservation(runResult{Out: "\"foobar\"\n"}, false, quoted, nil)
		if (got.Norm == "foobar") != quoted {
			t.Fatal(got)
		}
	}
	if buildArgv(Impl{Bin: "x", Cfg: Adapter{Eval: []string{"{expr}"}}}, aCase{Mode: "eval", Expr: "{bin}"}, "")[0] != "{bin}" {
		t.Fatal("argument data treated as a template")
	}
}

func TestEmbeddedSuiteIsolation(t *testing.T) {
	s := defaultSuite()
	cleanup, err := s.preparePrograms()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, name := range []string{"eof-read.txt", "eof-lineread.txt", "load-echo-probe.shen"} {
		path := filepath.Join(s.cwdFor(aCase{Cwd: "."}), "programs", name)
		actual, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := embeddedPrograms.ReadFile("programs/" + name)
		if err != nil || string(actual) != string(expected) {
			t.Fatalf("embedded %s differs", name)
		}
	}
	cleanup()
	if _, err := os.Stat(s.Root); !os.IsNotExist(err) {
		t.Fatalf("suite directory survived cleanup: %v", err)
	}
}

func TestDeploymentEvidence(t *testing.T) {
	for _, row := range []struct{ a, b, second, want string }{
		{"SKIP", "SKIP", "ok", "FAIL"},
		{"PASS", "SKIP", "ok", "FAIL"},
		{"PASS", "FAIL", "ok", "FAIL"},
		{"PASS", "PASS", "other", "FAIL"},
		{"PASS", "PASS", "ok", "PASS"},
	} {
		results := map[string]*implResult{"a": {Norm: "ok", Status: row.a}, "b": {Norm: row.second, Status: row.b}}
		if got := deployVerdict(results, "ok"); got.Verdict != row.want {
			t.Fatalf("deployment %+v: %+v", row, got)
		}
		if row.want == "PASS" && deployVerdict(results, "missing").Verdict != "FAIL" {
			t.Fatal("accepted missing marker")
		}
	}
}

func TestRegistryPlatform(t *testing.T) {
	for os, key := range map[string]string{"windows": "win32", "linux": "linux", "darwin": "darwin"} {
		if got := registryPlatform(os); got != key {
			t.Errorf("%s maps to %s, expected %s", os, got, key)
		}
	}
}

func TestLauncherNotices(t *testing.T) {
	for _, prefix := range []string{"Picked up ", "NOTE: Picked up "} {
		for _, key := range []string{"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS"} {
			line := prefix + key + ":"
			for _, s := range []string{line, "  " + line + " -Dtest"} {
				if got := normalize(s+"\n42", nil); got != "42" {
					t.Fatalf("%q gave %q", s, got)
				}
			}
			for _, s := range []string{"printed " + line, prefix + key, prefix + key + "_USER:"} {
				if got := normalize(s, nil); got != s {
					t.Fatalf("%q gave %q", s, got)
				}
			}
		}
	}
}
