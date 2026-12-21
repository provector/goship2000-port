package amigamusic

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtraPublicationAndReuse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "extras", ExtraName)
	if err := ExportUnused(dir); err == nil {
		t.Fatal("missing pack accepted")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("empty extras directory created")
	}
	fixture := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if fixture == "" {
		t.Skip("requires accepted music pack")
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(fixture), PackName))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, PackName), b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = ExportUnused(dir); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = ExportUnused(dir); err != nil {
		t.Fatal(err)
	}
	next, _ := os.Stat(path)
	if !os.SameFile(first, next) || !next.ModTime().Equal(first.ModTime()) {
		t.Fatal("matching file rewritten")
	}
	if err = os.WriteFile(path, []byte("private file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = ExportUnused(dir); err == nil {
		t.Fatal("conflict unreported")
	}
	if s, _ := os.ReadFile(path); string(s) != "private file" {
		t.Fatal("overwritten")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(filepath.Join(dir, PackName), 1200); err != nil {
		t.Fatal(err)
	}
	if err = ExportUnused(dir); err == nil {
		t.Fatal("damaged pack accepted")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("partial output")
	}
}
