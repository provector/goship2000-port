package setupui

import (
	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestVariantSetup(t *testing.T) {
	u := uiUI(t)
	u.open("graphics")
	c := &u.Doc.Config
	for _, name := range []string{configuration.OpenGLLegacy, configuration.OpenGLEnhanced, configuration.Integer, configuration.Floating, configuration.OpenGLLegacy} {
		row := settingRow(t, u, "renderer")
		if c.GPU.Renderer(c.Runtime) != name {
			t.Fatal(name, c.GPU)
		}
		sync := false
		for _, s := range u.settings {
			switch s.ID {
			case "vsync":
				sync = true
			case "render_scale", "game_window":
				if (len(s.Choices) == 9) != c.GPU.OpenGL {
					t.Fatal(name, s.Choices)
				}
			case "presentation":
				if (len(s.Choices) == 6) != c.GPU.OpenGL {
					t.Fatal(name, s.Choices)
				}
			}
		}
		if sync != c.GPU.OpenGL {
			t.Fatal("VSync", name)
		}
		u.activate(row)
	}
	u.activate(settingRow(t, u, "vsync"))
	if !c.GPU.VSync {
		t.Fatal("toggle")
	}
	u.activate(settingRow(t, u, "modern_defaults"))
	u.App.GetFocus().InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), u.focusForTest)
	if c.GraphicsPreset() != "modern" || c.GPU.Legacy || c.GPU.VSync {
		t.Fatal(c.GPU)
	}
}
