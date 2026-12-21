package menus

import (
	"gunship2000-assets/game/configuration"
	"path/filepath"
	"testing"
)

func TestPortChord(t *testing.T) {
	for mask, want := range []int{-1, 0, portPage, -1, -1, -1, -1, debugRoot} {
		if got := graphicsChord(mask&1 != 0, mask&2 != 0, mask&4 != 0); got != want {
			t.Fatal(mask, got)
		}
	}
}
func TestPortEnterFallsThroughToConfirmation(t *testing.T) {
	var g graphicsOptions
	g.page = portPage
	rows, _, _ := g.portRows()
	for i, name := range rows {
		g.row = i
		if g.debugAction() {
			t.Errorf("debug handler consumed Enter on %s", name)
		}
	}
}

func TestPortRemember(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	d, _, err := configuration.Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	c := &d.Config
	if err = c.GPU.Select(&c.Runtime, configuration.Floating); err != nil {
		t.Fatal(err)
	}
	c.Runtime.SetResolution("800x600")
	c.Runtime.Distance.Terrain = 6
	c.Runtime.Distance.Objects = 4
	c.Runtime.SetGPSSpeed(9)
	c.SimplifiedFields = true
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	initial := c.Runtime
	o := WindowOptions{AppDirectory: dir, InstallDirectory: dir, Port: *c, GPU: c.GPU, Runtime: c.Runtime, FrontEnd: &FrontEnd{SimplifiedFields: true, ModernVisibility: c.ModernVisibility, ModernLongbow: c.ModernLongbow, Atmosphere: c.Atmosphere}}
	g := graphicsOptions{gpu: c.GPU, original: displayPreferences{runtime: c.Runtime}, row: 1}
	g.draft = g.original
	g.openDebug(o.FrontEnd)
	g.beginPort(&o)
	g.row = 1
	g.page = portPage
	g.cycle(1)
	if g.edit.GraphicsPreset() != "original" {
		t.Fatal("original")
	}
	g.cycle(1)
	if !g.gpu.OpenGL || !g.gpu.MapTerrain || g.edit.GraphicsPreset() != "modern" {
		t.Fatal("modern")
	}
	var p pendingGraphics
	if !p.accept(&g, o.GPU) {
		t.Fatal("lost pending")
	}
	load := func() configuration.Config {
		doc, err := configuration.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Config
	}
	if load().Runtime != initial {
		t.Fatal("premature save")
	}
	if err = p.save(o); err != nil {
		t.Fatal(err)
	}
	after := load()
	if after.GraphicsPreset() != "modern" {
		t.Fatalf("restart %+v", after.Runtime)
	}
	if err = after.ApplyGraphicsPreset("custom"); err != nil || after.Runtime != initial || !after.SimplifiedFields || after.GPU.OpenGL {
		t.Fatal("custom", err, after.Runtime, initial)
	}
}
