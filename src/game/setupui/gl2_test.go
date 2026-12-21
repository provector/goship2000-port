package setupui

import (
	"gunship2000-assets/game/configuration"
	"strings"
	"testing"
)

func TestGL2Selection(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	u.home()
	u.open("graphics")
	r := settingRow(t, u, "renderer")
	u.activate(r)
	if !u.Doc.Config.GPU.OpenGL {
		t.Fatal("renderer not applied")
	}
	u.change(settingRow(t, u, "adapter"), configuration.High)
	for _, key := range []string{"terrain_distance", "object_distance"} {
		i := settingRow(t, u, key)
		u.Table.Select(i, 0)
		for range 10 {
			d.tap(padRight)
		}
		if !strings.Contains(u.Table.GetCell(i, 1).Text, "Entire Map") {
			t.Fatal(key)
		}
	}
	u.activate(r)
	if !u.Doc.Config.GPU.MapObjects || u.Doc.Config.GPU.OpenGL {
		t.Fatal("software fallback lost map")
	}
	u.activate(r)
	if u.Doc.Config.GPU.Renderer(u.Doc.Config.Runtime) != configuration.Floating {
		t.Fatal("expected Floating")
	}
	u.activate(r)
	if e := u.Doc.Save(); e != nil {
		t.Fatal(e)
	}
	saved, e := configuration.LoadAt(u.Doc.Path, u.Doc.InstallDirectory())
	if e != nil {
		t.Fatal(e)
	}
	g := saved.Config.GPU
	if !g.OpenGL || !g.MapObjects || !g.MapTerrain || g.Adapter != configuration.High {
		t.Fatal(g)
	}
}
