package menus

import (
	"bytes"
	"testing"

	"gunship2000-assets/game/render3d"
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
)

func TestDisplayAtmosphereLimits(t *testing.T) {
	a, _ := benchmarkScenes(t)
	rr, err := render3d.New(a.World)
	if err != nil {
		t.Fatal(err)
	}
	s := render3d.Scene{World: "EURO9", Resolution: "800x600", GraphicsOptions: a.World.GraphicsOptions, PaletteBank: "GREY", FloatingGeometry: true, View: render3d.FullView(), Camera: render3d.Camera{Pose: render3d.Pose{H0: 163899, H1: 453966, Height: 4500}, Angles: [3]uint16{63898, 41969, 0}}}
	draw := func(terrain, objects int, v render3d.Visibility, cfg atmosphere.Settings) []byte {
		d := make([]byte, s.TargetPixels())
		if _, err := rr.DrawAtmosphereWithSettings(s, nil, d, distance.Settings{Terrain: terrain, Objects: objects}, v, nil, cfg); err != nil {
			t.Fatal(err)
		}
		return d
	}
	cfg := atmosphere.Defaults()
	if bytes.Equal(draw(0, 0, render3d.Poor, cfg), draw(0, 0, render3d.UnknownVisibility, cfg)) {
		t.Fatal("Poor missing on Original grid")
	}
	for _, objects := range []int{0, 7, 8} {
		cfg = atmosphere.Defaults()
		clear := draw(8, objects, render3d.UnknownVisibility, cfg)
		if !bytes.Equal(draw(7, min(objects, 7), render3d.UnknownVisibility, cfg), draw(7, min(objects, 7), render3d.Excellent, cfg)) {
			t.Fatal("Excellent faded")
		}
		if bytes.Equal(clear, draw(8, objects, render3d.Poor, cfg)) {
			t.Fatal("Poor missing", objects)
		}
		cfg.Maximum = 0
		if !bytes.Equal(clear, draw(8, objects, render3d.Poor, cfg)) {
			t.Fatal("zero strength")
		}
		cfg.Maximum = 100
		cfg.PoorStart = 100
		if !bytes.Equal(clear, draw(8, objects, render3d.Poor, cfg)) {
			t.Fatal("disabled start")
		}
		cfg.PoorStart = 0
		if bytes.Equal(clear, draw(8, objects, render3d.Poor, cfg)) {
			t.Fatal("zero onset")
		}
	}
}

// Change descriptions and tuning on a single warm renderer. A fresh
// renderer at the equivalent zero-divergence strength is the control.
func TestAtmosphereCacheChanges(t *testing.T) {
	a, _ := benchmarkScenes(t)
	rr, err := render3d.New(a.World)
	if err != nil {
		t.Fatal(err)
	}
	s := render3d.Scene{World: "EURO9", Resolution: "800x600", GraphicsOptions: a.World.GraphicsOptions, PaletteBank: "GREY", FloatingGeometry: true, View: render3d.FullView(), Camera: render3d.Camera{Pose: render3d.Pose{H0: 163899, H1: 453966, Height: 4500}, Angles: [3]uint16{63898, 41969, 0}}}
	p := RenderingPreview{Scene: s, Renderer: rr, distance: distance.Settings{Terrain: 8, Objects: 8}}
	for _, q := range []struct {
		actual              render3d.Visibility
		force               string
		base, div, expected int
	}{
		{render3d.Good, "Automatic", 50, 50, 25},
		{render3d.Limited, "Automatic", 50, 50, 50},
		{render3d.Limited, "Poor", 50, 50, 75},
		{render3d.Poor, "Good", 50, 50, 25},
		{render3d.Poor, "Automatic", 70, 50, 100},
		{render3d.Poor, "Automatic", 70, 0, 70},
		{render3d.Poor, "Automatic", 50, 50, 75},
	} {
		cfg := atmosphere.Defaults()
		cfg.Maximum, cfg.Divergence, cfg.Force = q.base, q.div, q.force
		cfg.Profiles = cfg.Legacy()
		p.atmosphere, p.visibility = cfg, q.actual
		got, want := make([]byte, s.TargetPixels()), make([]byte, s.TargetPixels())
		if _, err := p.drawDisplay(s, nil, got); err != nil {
			t.Fatal(err)
		}
		if p.atmosphere != cfg {
			t.Fatal("preferences changed")
		}
		fresh, err := render3d.New(a.World)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Maximum, cfg.Divergence = q.expected, 0
		cfg.Profiles = cfg.Legacy()
		if _, err = fresh.DrawAtmosphereWithSettings(s, nil, want, p.distance, p.displayVisibility(), nil, cfg); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal(q)
		}
	}
}
