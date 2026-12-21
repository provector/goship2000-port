package configuration

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
	"gunship2000-assets/internal/userpack"
)

func TestModernPlayerStartup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, userpack.ConfigName)
	open := func() *Document {
		t.Helper()
		d, err := InitializePlayerAt(path, dir)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	check := func(c Config, panel bool) {
		t.Helper()
		r := c.Runtime
		// An explicit Original Longbow survives the one-time Modern upgrade.
		// Check that override separately, then check every remaining PORT choice.
		if c.ModernLongbow != panel {
			t.Fatal("panel preference lost")
		}
		c.ModernLongbow = true
		if !c.ModernDefaultsApplied || c.PortPreset() != "modern" || c.SimplifiedFields ||
			r.Distance != (distance.Settings{Terrain: 5, Objects: 5}) || r.SimulationResolution != "640x480" ||
			r.SimulationRenderScale != 2 || !r.FloatingGeometry || r.PresentationMode != "smooth" || r.PresentationFPS != 60 ||
			c.Atmosphere != atmosphere.Defaults() {
			t.Fatalf("unexpected defaults: port=%s runtime=%+v atmosphere=%+v", c.PortPreset(), r, c.Atmosphere)
		}
	}
	d := open()
	check(d.Config, true)
	legacy := func(d *Document) {
		c := &d.Config
		if err := c.ApplyPortPreset("original"); err != nil {
			t.Fatal(err)
		}
		if err := c.Runtime.SetResolution("320x200"); err != nil {
			t.Fatal(err)
		}
		c.Runtime.Distance = distance.Settings{DisableImproved: true, DisableObjectLOD: true, DisableVegetationLOD: true}
		c.Runtime.FloatingGeometry = false
		c.Runtime.SetFramerate("stepped")
		c.SimplifiedFields = true
		c.Atmosphere.Maximum, c.Atmosphere.Divergence = 0, 0
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
	}
	d.Config.ModernDefaultsApplied = false
	d.Config.WindowWidth, d.Config.WindowHeight = 1600, 1200
	d.Config.MusicVolume = 37
	d.Config.Audio.Effects = EditionAmiga
	d.Config.Runtime.CollectiveRepeatDelayMS = 600
	legacy(d)
	old, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if old.Config.ModernDefaultsApplied || old.Config.PortPreset() != "original" || old.Config.Atmosphere.Maximum != 0 {
		t.Fatal("read-only load migrated player")
	}
	d = open()
	check(d.Config, false)
	if d.Config.WindowWidth != 1600 || d.Config.WindowHeight != 1200 || d.Config.MusicVolume != 37 || !reflect.DeepEqual(d.Config.Audio, old.Config.Audio) || d.Config.Runtime.CollectiveRepeatDelayMS != 600 {
		t.Fatal("unrelated preferences changed")
	}
	if !reflect.DeepEqual(open().Config, d.Config) {
		t.Fatal("unstable second launch")
	}
	legacy(d)
	if !reflect.DeepEqual(open().Config, d.Config) {
		t.Fatal("player choices reapplied or lost on restart")
	}
}

func TestModernMigrationFailurePreservesPack(t *testing.T) {
	for _, bad := range []string{`{"format_version":`, `{"format_version":1,"retained":"` + strings.Repeat("x", MaxConfigBytes-100) + `"}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, userpack.ConfigName)
		if _, _, err := Initialize(path); err != nil {
			t.Fatal(err)
		}
		raw, err := userpack.ReadConfig(dir, "settings.json")
		if err != nil {
			t.Fatal(err)
		}
		if err = userpack.Locked(path, func() error {
			return userpack.PatchLocked(path, []userpack.Change{{Name: "settings.json", Before: raw, After: []byte(bad)}})
		}); err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = InitializePlayerAt(path, dir)
		if err == nil || len(bad) > 100 && !strings.Contains(err.Error(), "settings exceed") {
			t.Fatalf("expected malformed input or migration write limit, got %v", err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("failed migration damaged pack", err)
		}
	}
}
