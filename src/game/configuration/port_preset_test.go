package configuration

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPortPreset(t *testing.T) {
	c := DefaultConfig()
	c.SimplifiedFields = true
	c.Runtime.Distance.Terrain = 7
	c.Runtime.Distance.Objects = 6
	c.Original = "custom-location"
	if !c.ModernLongbow || c.PortPreset() != "modern" {
		t.Fatal(c.PortPreset())
	}
	orig := c
	if c.ApplyPortPreset("original") != nil || c.ModernLongbow || c.PortPreset() != "original" {
		t.Fatal(c.PortPreset())
	}
	c.ModernVisibility = true
	if c.PortPreset() != "custom" || c.ApplyPortPreset("custom") == nil {
		t.Fatal("custom")
	}
	if c.ApplyPortPreset("modern") != nil || !reflect.DeepEqual(orig, c) {
		t.Fatal("other settings changed")
	}
	path := filepath.Join(t.TempDir(), "config.cfg")
	if e := os.WriteFile(path, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	d, e := Load(path)
	if e != nil || d.Config.ModernLongbow || d.Config.ModernVisibility {
		t.Fatal("migration", e)
	}
	if e = d.Config.ApplyPortPreset("modern"); e != nil {
		t.Fatal(e)
	}
	if e = d.Save(); e != nil {
		t.Fatal(e)
	}
	d, e = Load(path)
	if e != nil || d.Config.PortPreset() != "modern" {
		t.Fatal("save", e)
	}
}
