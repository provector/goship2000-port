package menus

import (
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestVariantQuickMenu(t *testing.T) {
	c := configuration.DefaultConfig()
	g := graphicsOptions{gpu: c.GPU}
	g.draft.runtime = c.Runtime
	for _, v := range []string{configuration.OpenGLLegacy, configuration.OpenGLEnhanced, configuration.Integer, configuration.Floating} {
		if g.gpu.Renderer(g.draft.runtime) != v {
			t.Fatal(v, g.values())
		}
		g.row = 0
		g.move(-1)
		if !g.gpu.OpenGL {
			if g.row != 6 {
				t.Fatal("software sync")
			}
		} else {
			if g.row != 7 {
				t.Fatal("sync unavailable")
			}
			g.cycle(1)
			g.row = 2
			for _, want := range []int{120, 144, 240, 60, 30, 60} {
				g.cycle(1)
				if g.draft.runtime.PresentationFPS != want {
					t.Fatal(want, g.values())
				}
			}
		}
		g.row = 1
		g.cycle(1)
	}
}
