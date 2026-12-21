package configuration

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestVariantSaveSwitchAndPreset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Filename)
	doc, e := InitializePlayerAt(path, dir)
	if e != nil {
		t.Fatal(e)
	}
	c := &doc.Config
	if c.GPU.Renderer(c.Runtime) != OpenGLLegacy || c.GPU.WorldOptions().PatternIndex() != 0 || c.GPU.WorldOptions().Weather.Mode != "Original" {
		t.Fatal(c.GPU)
	}
	if err := c.ApplyGraphicsPreset("modern"); err != nil {
		t.Fatal(err)
	}
	g, w := ModernSurfaces()
	if c.GPU.Renderer(c.Runtime) != OpenGLEnhanced || c.GPU.VSync || c.Runtime.PresentationFPS != 60 || c.Runtime.SimulationResolution != "1600x1200" || !c.ModernVisibility || c.GroundDetail != g || c.WaterDetail != w || c.GPU.Weather.Mode != "Enhanced" || c.GPU.PatternIndex() != 1 {
		t.Fatal(c.GPU)
	}
	c.GPU.VSync = true
	c.GroundDetail.Percent = 0
	c.WaterDetail.Motion = false
	c.WaterDetail.Range = 180
	c.GPU.Weather.Mode = "Combined"
	if c.Runtime.SetResolution("2880x2160") != nil || c.SetWindowChoice("1920x1440") != nil || c.GPU.SetRate(&c.Runtime, "144fps") != nil {
		t.Fatal("selection")
	}
	personal := c.graphicsChoice()
	for _, v := range []string{"original", "modern", "custom"} {
		if e = c.ApplyGraphicsPreset(v); e != nil {
			t.Fatal(e)
		}
	}
	if c.graphicsChoice() != personal {
		t.Fatal("custom")
	}
	for _, name := range []string{OpenGLLegacy, Integer, Floating, OpenGLLegacy, OpenGLEnhanced} {
		if err := c.GPU.Select(&c.Runtime, name); err != nil {
			t.Fatal(err)
		}
		if !c.GPU.OpenGL && (ExtendedSize(c.Runtime.SimulationResolution) || c.Runtime.PresentationFPS > 60 || len(c.GPU.Rates()) != 2 || c.SetWindowChoice("2880x2160") == nil) {
			t.Fatal("software choices")
		}
		if e = doc.Save(); e != nil {
			t.Fatal(e)
		}
		doc, e = Load(path)
		if e != nil {
			t.Fatal(e)
		}
		c = &doc.Config
		if c.GPU.Renderer(c.Runtime) != name || !c.GPU.VSync || c.GroundDetail != personal.Ground || c.WaterDetail != personal.Water || c.GPU.Weather.Mode != "Combined" {
			t.Fatal(name, c.GPU)
		}
	}
	if c.graphicsChoice() != personal || c.WindowWidth != 1920 {
		t.Fatal("lost Enhanced", c.graphicsChoice(), personal)
	}
	// Simulate an existing pre-variant preference, including explicit zero.
	data, _ := json.Marshal(c)
	var raw map[string]any
	json.Unmarshal(data, &raw)
	delete(raw["graphics_device"].(map[string]any), "legacy_gl")
	data, _ = json.Marshal(raw)
	d, e := decodeSettings(path, data)
	if e != nil || d.Config.graphicsChoice() != personal {
		t.Fatal("migration", e)
	}
}
