package storeowner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectoryOwnershipAcrossRuntimes(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "one"), filepath.Join(dir, "two")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(a, "new", "saves")
	table := func() (*os.File, error) { return legacyTable(filepath.Join(dir, "missing", "table")) }
	normal := func() (*os.File, error) { return legacyTable(filepath.Join(dir, "table")) }
	for i, first := range []func() (*os.File, error){table, normal} {
		t.Setenv("XDG_RUNTIME_DIR", a)
		g, err := acquire([]Tree{{missing, true}}, first)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(missing, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_RUNTIME_DIR", b)
		second := normal
		if i == 1 {
			second = table
		}
		for _, p := range []string{a, missing, filepath.Join(missing, "career")} {
			if h, err := acquire([]Tree{{p, true}}, second); !errors.Is(err, ErrInUse) {
				if h != nil {
					h.Close()
				}
				t.Fatalf("overlap %q: %v", p, err)
			}
		}
		h, err := acquire([]Tree{{b, true}}, second)
		if err != nil {
			t.Fatal(err)
		}
		h.Close()
		if err = g.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
func TestGuardRejectsUnsafeTable(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "absent"), link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, dir} {
		if f, err := legacyTable(path); err == nil || f != nil || !strings.Contains(err.Error(), path) || errors.Is(err, ErrInUse) {
			t.Fatal(path, err)
		}
	}
}
