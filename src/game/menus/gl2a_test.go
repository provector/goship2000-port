//go:build !headless

package menus

import (
	"gunship2000-assets/game/configuration"
	"testing"
	"time"
)

func TestGL2aRejectPreview(t *testing.T) {
	start := configuration.Defaults()
	start.FloatingGeometry = true
	start.PresentationFPS = 47
	old := configuration.GraphicsDevice{MapTerrain: true, MapObjects: true}
	opt := WindowOptions{Runtime: start, GPU: old}
	for _, fps := range []int{47, 60} {
		g := &graphicsOptions{row: 1, gpu: old, dirty: true}
		g.original.runtime = start
		g.draft = g.original
		g.cycle(1)
		g.draft.runtime.PresentationFPS = fps
		s := graphicsWindow{menu: g, confirmAfterUpload: true}
		var w worldDisplay
		w.cpu = true
		if !g.gpu.OpenGL {
			t.Fatal("preview not selected")
		}
		if _, e := w.candidate(nil, g.gpu); e == nil {
			t.Fatal("CPU context accepted")
		}
		var target int32
		if !s.restoreRuntime(&opt, func(n int32) { target = n }) || g.draft.runtime != start || g.gpu != old || s.confirmAfterUpload || fps != 47 && target != 47 || fps == 47 && target != 0 {
			t.Fatal("rollback", g, target)
		}
	}
}
func TestGL2aOverlayAndStaleSample(t *testing.T) {
	p := &RenderingPreview{}
	c := &FrontEnd{Rendering: p, Screen: ScreenScene}
	if activeRenderer(c, true) != "GL" || activeRenderer(c, false) != "INT" {
		t.Fatal("mode")
	}
	p.Scene.FloatingGeometry = true
	if activeRenderer(c, false) != "FP" || activeRenderer(nil, false) != "UI" {
		t.Fatal("software")
	}
	for _, q := range []struct {
		n     int
		whole bool
		want  string
	}{{0, false, " 0%"}, {31, true, "* 31%"}, {-1, false, " N/A"}, {101, false, " N/A"}} {
		u := measured(q.n, q.whole)
		if u.label(time.Now()) != q.want || u.label(time.Now().Add(3*time.Second)) != " N/A" {
			t.Fatal(q)
		}
	}
}
