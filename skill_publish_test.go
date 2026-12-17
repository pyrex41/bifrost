package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pyrex41/shen-go/kl"
)

func TestSkillPublicationFailures(t *testing.T) {
	for _, tt := range []struct{ fail, want string }{
		{"", "copy backup place discard"},
		{"copy", "copy discard"},
		{"backup", "copy backup discard"},
		{"copy discard", "copy discard"},
		{"place", "copy backup place restore discard"},
		{"place restore", "copy backup place restore"},
		{"discard", "copy backup place discard"},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			var got []string
			err := publishSkill(kl.MakeSymbol("replace"), func(op string) error {
				got = append(got, op)
				if strings.Contains(tt.fail, op) {
					return errors.New(op)
				}
				return nil
			})
			if strings.Join(got, " ") != tt.want || (err == nil) != (tt.fail == "") {
				t.Fatalf("steps %v error %v", got, err)
			}
			for _, msg := range strings.Fields(tt.fail) {
				if !strings.Contains(err.Error(), msg) {
					t.Fatal(err)
				}
			}
		})
	}
}

type unreadableSkill struct{ fs.FS }

func (s unreadableSkill) ReadFile(name string) ([]byte, error) {
	if name == "s/z.md" {
		return nil, errors.New("unreadable z.md")
	}
	return fs.ReadFile(s.FS, name)
}

func TestSkillFailedCopyPreservesInstallation(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "s")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dest, "SKILL.md")
	if err := os.WriteFile(file, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	source := unreadableSkill{fstest.MapFS{"s/SKILL.md": {Data: []byte("replacement")}, "s/z.md": {}}}
	if err := installSkill(source, "s", dest, false, true, false); err == nil || !strings.Contains(err.Error(), "unreadable z.md") {
		t.Fatalf("copy error %v", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "original" {
		t.Fatalf("original %q %v", data, err)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 1 {
		t.Fatalf("leaked scratch files %v %v", files, err)
	}
}
