//go:build !headless

package menus

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/controllers"
	"testing"
)

func TestD2GraphicsBindings(t *testing.T) {
	g, b := controllerDevice(&FrontEnd{})
	s := graphicsWindow{}
	profile := g.live.Config.Profiles["p"]
	for i, id := range []string{"menu.up", "menu.down", "menu.left", "menu.right"} {
		controllers.SetBinding(&profile, id, controllers.Binding{Kind: "control", Control: &controllers.Control{Kind: "button", Index: 2 + i}})
	}
	g.live.Config.Profiles["p"] = profile
	buttons := b.s.States[9].Buttons
	buttons[0] = true
	if len(s.controllerKeys(g, nil, true)) != 0 {
		t.Fatal("opening press leaked")
	}
	buttons[0] = false
	s.controllerKeys(g, nil, true)
	for i, key := range []int32{rl.KeyEnter, rl.KeyEscape, rl.KeyUp, rl.KeyDown, rl.KeyLeft, rl.KeyRight} {
		buttons[i] = true
		if keys := s.controllerKeys(g, nil, true); len(keys) != 1 || keys[0] != key {
			t.Fatal(i, keys)
		}
		if len(s.controllerKeys(g, nil, true)) != 0 {
			t.Fatal("repeat", i)
		}
		buttons[i] = false
		s.controllerKeys(g, nil, true)
	}
}
