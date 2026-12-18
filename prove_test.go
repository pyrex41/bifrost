package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThornCommand(t *testing.T) {
	if route([]string{"prove"}) != "prove" {
		t.Fatal("prove must not run the test matrix")
	}
	if code := run([]string{"prove", "problem.shen", "--compare", "--compile", "solve"}); code != 2 {
		t.Fatalf("expected usage error for incompatible proof options, got %d", code)
	}
}

func TestThornKernel(t *testing.T) {
	t.Setenv(kernelEnv, "43.9")
	a, err := loadAdapters()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.effective("shen-jit")
	if err != nil || cfg.Kernel != "43.9" || cfg.Build == nil || cfg.Build.Cwd != "../shen-thorn" || cfg.Install.Ref != "0c68fa33f7680db134e019736a73bd90f98f4d49" {
		t.Fatal(cfg, err)
	}
	if _, err := a.effective("shen-cl"); err == nil {
		t.Fatal("advertised an unsupported host")
	}
}

func TestThornProofOffsets(t *testing.T) {
	for _, tc := range []struct {
		src, actual string
		ok          bool
	}{
		{"", "x7 f5 x8", true}, {"", "x7 f5 x9", false}, {"", "c7 f5 x8", false},
		{"(intern X)", "x7 f5 x8", false}, {"x1", "x7 f5 x8", false}, {"x1", "x1 f2 x2", true},
		{"", "x7 f5 x8 plus", false}, {"", "x7 f5 x-1", false},
	} {
		if sameThornProof([]byte("x1 f2 x2"), []byte(tc.actual), []byte(tc.src)) != tc.ok {
			t.Errorf("%+v", tc)
		}
	}
}

func TestThornRejectsPartialEvidence(t *testing.T) {
	dir := t.TempDir()
	const result = "123 inferences, equality = false"
	if err := verifyThorn(dir, nil, nil, false); err == nil {
		t.Fatal("accepted empty run")
	}
	if err := verifyThorn(dir, nil, []string{result}, false); err == nil {
		t.Fatal("accepted missing proof")
	}
	if err := os.WriteFile(filepath.Join(dir, "proof-1"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	err := verifyThorn(dir, nil, thornRecords(result+"\r\n[p a] is unproved\r\n"), false)
	if err == nil || !strings.Contains(err.Error(), "1 of 1 queries unproved") {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "proof-1"), []byte("proof"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyThorn(dir, nil, []string{result, result}, false); err == nil {
		t.Fatal("ignored missing second proof")
	}
	if err := verifyThorn(dir, nil, []string{result}, true); err == nil {
		t.Fatal("accepted absent stock proof")
	}
}
