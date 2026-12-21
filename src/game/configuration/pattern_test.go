package configuration

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMemoryPatternPersistence(t *testing.T) {
	if !slices.Equal(PatternModes(), []string{"Software Replica", "Wind Cycle"}) || DefaultConfig().GPU.PatternIndex() != 1 {
		t.Fatal(PatternModes())
	}
	for _, old := range []string{"", "Current", "Subtle", "Directional", "Historical", "Wind Ripple", "Gusts", "Layered", "unknown", "Software Replica", "Wind Cycle"} {
		path := filepath.Join(t.TempDir(), "config.cfg")
		raw := `{"graphics_device":{"pattern_motion":"` + old + `","adapter":"Automatic","opengl":true}}`
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		d, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		want := "Software Replica"
		if old == "Wind Cycle" || old == "" {
			want = "Wind Cycle"
		}
		if g := d.Config.GPU; g.PatternMotion != want || !g.OpenGL || g.Adapter != "Automatic" {
			t.Fatal(old, g)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != raw {
			t.Fatal("load wrote settings")
		}
		for _, name := range []string{"Wind Cycle", "Software Replica"} {
			d.Config.GPU.PatternMotion = name
			if err := d.Save(); err != nil {
				t.Fatal(err)
			}
			d, err = Load(path)
			if err != nil || d.Config.GPU.PatternMotion != name {
				t.Fatal(name, err)
			}
		}
	}
}
func TestWindUpgradeAndCustom(t *testing.T) {
	c := DefaultConfig()
	if !c.GPU.OpenGL || !c.GPU.Legacy {
		t.Fatal("fresh renderer must be OpenGL Legacy")
	}
	c.GPU.PatternMotion = "Software Replica"
	personal := c.graphicsChoice()
	if err := c.ApplyGamePreset("modern"); err != nil || c.GPU.PatternMotion != "Wind Cycle" {
		t.Fatal(err, c.GPU)
	}
	c.GraphicsMemory.ModernPattern = ""
	c.GPU.PatternMotion = "Software Replica"
	if c.GraphicsPreset() != "modern" {
		t.Fatal("W8.2 lost preset")
	}
	if err := c.ApplyGamePreset("original"); err != nil || c.GPU.PatternIndex() != 0 {
		t.Fatal(err, c.GPU)
	}
	if err := c.ApplyGraphicsPreset("modern"); err != nil || c.GPU.PatternIndex() != 1 {
		t.Fatal(err, c.GPU)
	}
	if err := c.ApplyGraphicsPreset("custom"); err != nil || c.graphicsChoice() != personal {
		t.Fatal(err, c.GPU)
	}
}
