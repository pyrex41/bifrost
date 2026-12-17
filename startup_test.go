package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A fresh VM is necessary because Shen/Go's global symbol table survives
// between tests. The reference profile intentionally boots its kernel.
func TestRouterColdStart(t *testing.T) {
	if os.Getenv("BIFROST_TEST_COLD_START") != "child" {
		child := exec.Command(os.Args[0], "-test.run=^TestRouterColdStart$")
		child.Env = append(os.Environ(), "BIFROST_TEST_COLD_START=child")
		if out, err := child.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	if controller.started || controller.ready {
		t.Fatal("expected an empty controller")
	}
	if route([]string{"skills", "list"}) != "skills" {
		t.Fatal("cold command dispatch")
	}
	desc := skillDescription(skillsRoot(), "shen-review")
	row := skillListRow("shen-review", desc)
	if desc == "" || !strings.HasPrefix(row, "shen-review ") || !strings.Contains(row, desc[:min(len(desc), 40)]) {
		t.Fatalf("cold skill summary: %q", row)
	}
	if !controller.started || controller.ready != referenceKernel {
		t.Fatal("unexpected kernel initialization")
	}
	opts, _, ok := commandFlags("bifrost bench", []string{"--samples=0x11"})
	if !ok || opts["samples"] != "17" || !controller.ready {
		t.Fatal("failed to load command modules")
	}
	if got := skillListRow("shen-review", skillDescription(skillsRoot(), "shen-review")); got != row {
		t.Fatalf("summary changed after initialization: %q", got)
	}
}
