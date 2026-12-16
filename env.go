package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pyrex41/shen-go/kl"
)

// cmdEnv runs a command inside the composition of one or more port-owned Nix
// toolchains. Bifrost selects ports; each port remains responsible for pinning
// and exporting its own #toolchain package.
func cmdEnv(args []string, a *Adapters) int {
	plan := kl.ListToSlice(shenCall("bf.env-options", shenStrings(args), kl.MakeString(os.Getenv("BIFROST_PORTS_ROOT")), kl.Nil))
	if kl.GetSymbol(plan[0]) == "invalid" {
		fmt.Fprintf(os.Stderr, "bifrost env: unknown option %q\n", kl.GetString(plan[1]))
		return 2
	}
	root, ports := kl.GetString(plan[1]), stringList(plan[2])
	if len(ports) == 0 {
		fmt.Fprintln(os.Stderr, "usage: bifrost env [--root DIR] PORT [PORT ...|all] -- COMMAND [ARG ...]")
		return 2
	}
	if root == "" {
		root = filepath.Dir(a.baseDir)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost env:", err)
		return 2
	}
	selected, err := expandPortSelection(ports, a.names())
	if err != nil {
		fmt.Fprintln(os.Stderr, "bifrost env:", err)
		return 2
	}
	directories := make([]string, 0, len(selected))
	for _, port := range selected {
		portDir := filepath.Join(absRoot, port)
		if _, err := os.Stat(filepath.Join(portDir, "flake.nix")); err != nil {
			fmt.Fprintf(os.Stderr, "bifrost env: no port flake at %s\n", portDir)
			return 2
		}
		directories = append(directories, portDir)
	}
	self, _ := os.Executable()
	if _, err := exec.LookPath("nix"); err != nil {
		fmt.Fprintln(os.Stderr, "bifrost env: Nix is required to compose port toolchains")
		return 2
	}
	argv := shenCall("bf.env-argv", shenStrings(directories), plan[3], kl.MakeString(os.Getenv("SHELL")), kl.MakeString(self))
	return runForeground(stringList(argv), "")
}

func expandPortSelection(requested, known []string) ([]string, error) {
	result := shenCall("bf.port-selection", shenStrings(requested), shenStrings(known), kl.Nil)
	rows := kl.ListToSlice(result)
	if len(rows) > 0 && kl.IsSymbol(rows[0]) {
		return nil, fmt.Errorf("unknown port %q (known: %s)", kl.GetString(rows[1]), strings.Join(known, ", "))
	}
	return stringList(result), nil
}
