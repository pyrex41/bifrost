package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pyrex41/shen-go/kl"
)

func TestNormalizedKLIgnoresScopedGeneratedNames(t *testing.T) {
	a := `(defun fib (V3925) (cond ((= 0 V3925) 0) (true (let W3926 (+ V3925 1) (let V3925 W3926 V3925)))))(defun g (V3927) V3927)`
	b := `(defun fib (V901) (cond ((= 0 V901) 0) (true (let W77 (+ V901 1) (let V2 W77 V2)))))(defun g (V3) V3)`
	if got, want := normalizedKL(a), normalizedKL(b); got != want {
		t.Fatalf("alpha-renamed forms differ\n got %s\nwant %s", got, want)
	}
}

func TestParseKLRejectsMalformedAndHandlesMultipleForms(t *testing.T) {
	if _, ok := parseKL(`(defun a () 1)(defun b () 2)`); !ok {
		t.Fatal("multiple forms rejected")
	}
	if _, ok := parseKL(`(defun a () 1`); ok {
		t.Fatal("unterminated form accepted")
	}
	if _, ok := parseKL(`(defun a () 1))`); ok {
		t.Fatal("unmatched close accepted")
	}
}

func TestNormalizedKLPreservesQuotedGeneratedNames(t *testing.T) {
	a := `(defun f (V1) (list V1 "V3925" V3925))`
	b := `(defun f (V2) (list V2 "V901" V901))`
	if normalizedKL(a) == normalizedKL(b) {
		t.Fatal("quoted or free generated names were incorrectly erased")
	}
}

func TestReadUserArtifactsRejectsFalsePassInputs(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "yggdrasil.manifest")
	if err := os.WriteFile(manifest, []byte(`("yggdrasil-manifest" 4)("user" "fib.kl")`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fib.kl"), []byte(`(defun fib (V1) V1)`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readUserArtifacts(dir, manifest); err != nil || len(got) != 1 {
		t.Fatalf("valid artifact rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fib.kl"), []byte(`(defun fib (V1) V1`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readUserArtifacts(dir, manifest); err == nil {
		t.Fatal("malformed user artifact accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "fib.kl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readUserArtifacts(dir, manifest); err == nil {
		t.Fatal("empty user artifact accepted")
	}
}

func TestScopePreservesFreeNamesAndShadowing(t *testing.T) {
	a := `(defun f (V1) (lambda W2 (let V1 W2 (cons V1 W2))))`
	b := `(defun f (V3) (lambda W4 (let V5 W4 (cons V5 W4))))`
	if normalizedKL(a) != normalizedKL(b) {
		t.Fatal("alpha-equivalent lambda rejected")
	}
	for _, bad := range []string{
		`(defun f (V1) (lambda W2 (let V1 W2 (cons L2 W2))))`,
		`(defun f (V1) (lambda W2 (let V1 V1 (cons V1 W2))))`,
	} {
		if normalizedKL(a) == normalizedKL(bad) {
			t.Fatal("scope change accepted")
		}
	}
}
func TestStrictMissingHosts(t *testing.T) {
	t.Setenv("BIFROST_PARITY_USER_KL", "1")
	if runYggdrasilParity(aCase{}, nil, false).Verdict != "FAIL" {
		t.Fatal("empty comparison passed")
	}
}

func TestStrictParityReadsEntireUserRecord(t *testing.T) {
	dir := t.TempDir()
	put := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(dir, "yggdrasil.manifest")
	put("yggdrasil.manifest", `("yggdrasil-manifest" 4)("user" "first.kl" "second.kl")`)
	put("first.kl", `(defun first () 1)`)
	if _, err := readUserArtifacts(dir, manifest); err == nil {
		t.Fatal("missing second program passed")
	}
	put("second.kl", `(defun second () 2)`)
	before, err := readUserArtifacts(dir, manifest)
	if err != nil {
		t.Fatal(err)
	}
	put("second.kl", `(defun second () 3)`)
	after, err := readUserArtifacts(dir, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if sameScope(before, after) {
		t.Fatal("changed second program passed")
	}
}

func TestStrictParityInertData(t *testing.T) {
	for _, src := range []string{"", " ", ")", `("unfinished)`, "(a)(b))"} {
		if _, ok := parseKL(src); ok {
			t.Fatalf("invalid source passed: %q", src)
		}
	}
	for _, src := range []string{
		`("user")`, `("user" "fib.kl" "fib.kl")`, `("user" "kernel.kl")`,
		`("user" "../fib.kl")`, `("user" "fib.kl" bad)`, `("user" ("fib.kl"))`,
	} {
		forms, ok := parseKL(src)
		if !ok || len(stringList(shenCall("bf.users", forms, kl.Nil))) != 0 {
			t.Fatalf("invalid manifest record passed: %q", src)
		}
	}
	if normalizedKL("(f\u2003x)") != normalizedKL("(f x)") ||
		normalizedKL("(f \"a\nb\")") == normalizedKL("(f \"a b\")") {
		t.Fatal("whitespace inside and outside literals was conflated")
	}
}

func TestParityRequiresIndependentLaunchers(t *testing.T) {
	t.Setenv("BIFROST_PARITY_USER_KL", "1")
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	result := runYggdrasilParity(aCase{}, map[string]Impl{"a": {Bin: path}, "b": {Bin: path}}, false)
	if result.Verdict != "FAIL" || result.Detail != "duplicate parity host b" {
		t.Fatal(result)
	}
}

func TestPortableParityPolicy(t *testing.T) {
	record := func(kernel, manifest, report, code string) kl.Obj {
		return parityRecord(map[string]string{"kernel.kl": kernel, "yggdrasil.manifest": manifest, "yggdrasil.manifest.txt": report, "fib.kl": code})
	}
	code := "(defun f (V1) V1)"
	first := record("k", "m", "r", code)
	for _, tc := range []struct {
		want string
		rows []kl.Obj
	}{
		{"insufficient", nil},
		{"insufficient", []kl.Obj{first}},
		{"agree", []kl.Obj{first, record("k", "m", "r", "(defun f (V2) V2)")}},
		{"users", []kl.Obj{first, first, record("k", "m", "r", "(defun f (V2) V1)")}},
		{"report", []kl.Obj{first, record("k", "m", "changed", code)}},
		{"artifacts", []kl.Obj{first, record("k", "changed", "r", code)}},
		{"artifacts", []kl.Obj{first, record("changed", "m", "r", code)}},
	} {
		if got := kl.GetSymbol(shenCall("bf.parity-policy", listObjects(tc.rows))); got != tc.want {
			t.Errorf("got %s want %s", got, tc.want)
		}
	}
}

func sameScope(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if v != b[k] && normalizedKL(v) != normalizedKL(b[k]) {
			return false
		}
	}
	return true
}

func TestParitySource(t *testing.T) {
	for raw, want := range map[string]string{
		"":                    "tests/fib.shen",
		`["a\"b.shen"]`:       `a"b.shen`,
		`["a.shen","b.shen"]`: "",
		`["a.shen"`:           "",
		`[123]`:               "",
		`[]`:                  "",
		`null`:                "",
	} {
		if got := paritySource(raw); got != want {
			t.Errorf("%s: got %q want %q", raw, got, want)
		}
	}
}
