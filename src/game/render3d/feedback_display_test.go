package render3d

import (
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/distance"
	"testing"
)

// An oracle independent of the display implementation. Agreement between two diagnostic fills is
// insufficient. Count the actual hatch on pixels owned by the source quad.
func TestEURO8DisplayPattern(t *testing.T) {
	b := materialsBundle(t)
	g := b.Geometries["world/EURO8/cell/45"]
	p := g.PlaneGroups[4].Children[3].Primitive
	if p.Colour != 0x26 || !DisplayFeedback(g, *p, true) || DisplayFeedback(g, *p, false) {
		t.Fatal("authored display role")
	}
	unknown := *g
	unknown.SourceHash = ""
	if DisplayFeedback(&unknown, *p, true) {
		t.Fatal("unknown slice admitted")
	}
	sw, e := New(b)
	if e != nil {
		t.Fatal(e)
	}
	s := Scene{World: "EURO8", Resolution: "1600x1200", View: FullView(), FloatingGeometry: true, GraphicsOptions: b.GraphicsOptions | 17, PaletteBank: "DAY", OwnshipID: "lead", Camera: Camera{Pose: Pose{H0: 454656, H1: 421888, Height: 2400}, Angles: [3]uint16{60000, 8500, 0}}}
	draw := func() []byte {
		out := make([]byte, s.TargetPixels())
		if _, e := sw.DrawDisplay(s, &VisualState{}, out, distance.Settings{Terrain: 8, Objects: 8, DisableObjectLOD: true, DisableVegetationLOD: true}); e != nil {
			t.Fatal(e)
		}
		return out
	}
	a := draw()
	s.SourceFillReference = true
	ref := draw()
	p.Colour = 0x1111
	defer func() { p.Colour = 0x26 }()
	mask := draw()
	n, hatch, control := 0, 0, 0
	for i, v := range ref {
		if mask[i] == v {
			continue
		}
		n++
		pattern := byte(0x24 | (((i % 1600 / 5 >> 2) ^ (i / 1600 / 6 >> 2)) & 3))
		if a[i] == pattern {
			hatch++
		}
		if v == pattern {
			control++
		}
		if a[i]&252 != 0x24 {
			t.Fatalf("outside family at %d", i)
		}
	}
	if n < 5900 || control*100 < n*98 || hatch*2 >= n {
		t.Fatal(n, control, hatch)
	}
	t.Log(n, control, hatch)
}

func TestFeedbackDisplayInventory(t *testing.T) {
	b := materialsBundle(t)
	n, fields := 0, 0
	for id, g := range b.Geometries {
		var visit func([]world.Group, string)
		visit = func(groups []world.Group, prefix string) {
			for _, q := range groups {
				if p := q.Primitive; p != nil && p.Colour > 0 && p.Colour < 256 && p.Opcode&128 == 0 {
					terrain := DisplayFeedback(g, *p, true)
					if terrain || DisplayFeedback(g, *p, false) {
						n++
					}
					if terrain {
						fields++
						if !((id == "world/EURO7/cell/29" && p == g.PlaneGroups[0].Children[2].Primitive) ||
							(id == "world/EURO7/cell/35" && (p == g.PlaneGroups[0].Children[3].Primitive || p == g.PlaneGroups[0].Children[4].Primitive || p == g.PlaneGroups[0].Children[5].Primitive)) ||
							(id == "world/EURO8/cell/45" && p == g.PlaneGroups[4].Children[3].Primitive)) {
							t.Fatal("unexpected green fill", id)
						}
					}
				}
				visit(q.Children, prefix)
			}
		}
		visit(g.PlaneGroups, id)
		visit(g.DirectGroups, id)
	}
	if fields != 5 {
		t.Fatalf("green field count changed: %d", fields)
	}
	if n != 12 {
		t.Fatalf("unresolved display audit changed: %d", n)
	}
}
