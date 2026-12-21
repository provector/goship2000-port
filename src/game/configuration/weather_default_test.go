package configuration

import (
	"path/filepath"
	"testing"
)

func TestModernWeatherRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), Filename)
	d, _, err := Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	c := &d.Config
	if c.GPU.Weather.Normalized().Mode != "Enhanced" {
		t.Error("fresh weather")
	}
	c.GPU.Weather.Mode = "Combined"
	c.GPU.Weather.SetGains("Storm", [4]int{0, 99, 167, 0})
	for _, step := range []struct{ name, want string }{{"original", "Original"}, {"modern", "Enhanced"}, {"custom", "Combined"}} {
		if step.name == "custom" {
			err = c.ApplyGraphicsPreset(step.name)
		} else {
			err = c.ApplyGamePreset(step.name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = d.Save(); err != nil {
			t.Fatal(err)
		}
		d, _, err = Initialize(path)
		if err != nil {
			t.Fatal(err)
		}
		c = &d.Config
		if c.GPU.Weather.Mode != step.want || c.GPU.Weather.Gains("Storm") != [4]int{0, 99, 167, 0} {
			t.Errorf("%s restored %v %v", step.name, c.GPU.Weather.Mode, c.GPU.Weather.Gains("Storm"))
		}
	}
}

func TestPreviousModernKeepsPersonalGraphics(t *testing.T) {
	c := DefaultConfig()
	c.GPU.Weather.Mode = "Original"
	personal := c.graphicsChoice()
	if err := c.ApplyGraphicsPreset("modern"); err != nil {
		t.Fatal(err)
	}
	// Simulate the saved GL5h Modern bundle including an older Custom slot.
	c.GraphicsMemory.ModernWeather = ""
	c.GPU.Weather.Mode = "Combined"
	if c.GraphicsPreset() != "modern" {
		t.Fatal("old bundle misidentified as manual edit")
	}
	if err := c.ApplyGraphicsPreset("modern"); err != nil {
		t.Fatal(err)
	}
	if c.GPU.Weather.Mode != "Enhanced" || c.GraphicsMemory.Personal != personal {
		t.Fatal(c.GraphicsMemory)
	}
	if err := c.ApplyGraphicsPreset("custom"); err != nil || c.graphicsChoice() != personal {
		t.Fatal(c.graphicsChoice(), err)
	}
}
