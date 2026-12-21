//go:build !headless

package menus

import (
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"image"
	"math"
	"testing"
)

func TestInfantryDisplayAim(t *testing.T) {
	a := &world.Bundle{Models: make([]string, 210), Geometries: map[string]*world.Geometry{"open": {Vertices: []world.Vertex{{0, 20, 0}}}, "covered": {Vertices: []world.Vertex{{0, 11, 0}}}}}
	a.Models[34], a.Models[42], a.Models[209] = "open", "covered", "sam"
	a.Geometries["sam"] = &world.Geometry{Vertices: []world.Vertex{{0, 26, 12}}}
	c := &render3d.CameraController{Mode: 10, TrackedID: "group"}
	p := RenderingPreview{Renderer: &render3d.Renderer{Assets: a}, ViewControls: c}
	for _, tc := range []struct {
		model    int
		mode     uint8
		id       string
		distance int
		top      float64
	}{
		{34, 10, "group", 136, 20}, {42, 10, "group", 64, 11}, {34, 4, "group", 136, 0}, {42, 6, "group", 64, 0}, {34, 10, "lost", 136, 0}, {209, 10, "group", 48, 26}, {209, 4, "group", 48, 0}, {209, 6, "group", 48, 0}, {53, 10, "group", 152, 0}, {13, 10, "group", 120, 0}, {1, 10, "group", 136, 0}, {33, 10, "group", 128, 0},
	} {
		c.Mode = tc.mode
		p.Cockpit.CameraMode = int(tc.mode)
		u := render3d.Instance{ID: tc.id, ModelID: tc.model, Pose: render3d.Pose{H0: 5000, H1: 5000, Height: 400}}
		s := render3d.Scene{Instances: []render3d.Instance{u}}
		s.Camera.Pose = render3d.Pose{H0: 5000, H1: 5000 - uint32(tc.distance), Height: 464}
		s.Camera.Angles[0] = 3000
		s.CameraFraction.Position[2] = .44
		p.Scene = s
		p.frameInfantry(&s)
		if tc.top == 0 {
			if s.Camera != p.Scene.Camera || s.CameraFraction != p.Scene.CameraFraction {
				t.Fatal("unrelated camera", tc)
			}
			continue
		}
		lens := render3d.TerrainCamera(s, 0)
		mid := float64(lens.Bounds.Top+lens.Bounds.Bottom+1) / 2
		pt := render3d.TerrainPixel(s, 0, tc.top/2-64, float64(tc.distance)-.44)
		if math.Abs(pt[1]-mid) > .01 {
			t.Fatalf("%+v projected %g want %g", tc, pt[1], mid)
		}
		seen := s
		p.frameInfantry(&s)
		if s.Camera != seen.Camera || s.CameraFraction != seen.CameraFraction || s.Camera.Pose != p.Scene.Camera.Pose || p.Scene.Camera.Angles[0] != 3000 || s.Camera.Angles[1] != 0 || c.TrackedID != "group" {
			t.Fatal("camera drift", tc)
		}
	}
}

func TestStartupClientRecovery(t *testing.T) {
	work := image.Rect(-1920, 40, 0, 1080)
	valid := displayWindow{x: -1810, y: 200, width: 817, height: 563}
	fit := func(w displayWindow) displayWindow { return recoverClient(w, work, 8, 36, 8, 8) }
	if fit(valid) != valid {
		t.Fatal("moved valid secondary window")
	}
	for _, bad := range []displayWindow{
		{x: 2147483598, y: 2147483640, width: 1920, height: 1200},
		{x: -32000, y: -32000, width: 817, height: 563},
		{x: 100, y: 100, width: 1024, height: 768},
		{x: -1500, y: 42, width: 640, height: 480},
		{width: 0, height: 0}, {width: 7680, height: 4320},
	} {
		v := fit(bad)
		outer := image.Rect(v.x-8, v.y-36, v.x+v.width+8, v.y+v.height+8)
		if v.width < 320 || v.height < 200 || !outer.In(work) || fit(v) != v {
			t.Fatalf("%+v => %+v", bad, v)
		}
	}
}

func TestManualResizeQuickAccept(t *testing.T) {
	g := graphicsOptions{}
	g.original.window = displayWindow{x: -850, y: 60, width: 817, height: 563}
	g.draft = g.original
	var p pendingGraphics
	if p.accept(&g, configuration.GraphicsDevice{}) || p.output {
		t.Fatal("accepted transient resize")
	}
	g.windowChosen = true
	g.windowCursor = "1024x768"
	g.draft.window.width = 1024
	g.draft.window.height = 768
	if !p.accept(&g, g.gpu) || !p.output {
		t.Fatal("lost explicit resolution")
	}
	before := p.window
	g.windowChosen = false
	g.draft = g.original
	if !p.accept(&g, g.gpu) || p.window != before {
		t.Fatal("no-op clobbered earlier selection")
	}
}
