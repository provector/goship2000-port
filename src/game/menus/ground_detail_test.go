package menus

import (
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestGroundDetailSettings(t *testing.T) {
	var c configuration.Config
	if normal := surfaceStart(c, false); !normal.ground.Disabled || normal.water.Mode != "Original" {
		t.Fatal(normal)
	}
	initial := surfaceStart(c, true)
	if initial.ground.Altitude != 0 || initial.ground.Range != 0 || initial.ground.Percent != 100 || !initial.ground.Slopes || initial.ground.Mode != "Off" || initial.water.Mode != "Sunlit" || initial.water.Percent != 75 || !initial.water.Motion || initial.water.Altitude != 0 || initial.water.Range != 0 {
		t.Fatal(initial)
	}
	for page, entry := range map[int]int{debugGround: 5, debugWater: 6} {
		g := graphicsOptions{}
		g.page = debugRoot
		g.row = entry
		g.surfacePreview = initial
		if !g.debugAction() || g.page != page || g.row != 0 {
			t.Fatal("entry")
		}
		v := &g.ground
		if page == debugWater {
			v = &g.water
		}
		g.cycle(1)
		if *v == initial.ground || *v == initial.water {
			t.Fatal("master")
		}
		g.cycle(-1)
		if g.surfacePreview != initial {
			t.Fatal("lost values")
		}
		for row := 1; row <= 3; row++ {
			g.move(1)
			if row < 3 {
				g.cycle(-1)
				g.cycle(-1)
			}
			before := *v
			g.cycle(1)
			switch row {
			case 1:
				before.Altitude += 5
			case 2:
				before.Range += 5
			case 3:
				before.Percent += 5
			}
			if *v != before || g.debugAction() {
				t.Fatal(row, *v)
			}
			for range 120 {
				g.cycle(-1)
			}
			_, _, bars := g.debugRows()
			if bars[row] != 0 {
				t.Fatal(bars)
			}
		}
		if v.Altitude != 25 || v.Range != 25 || v.Percent != 0 {
			t.Fatal(*v)
		}
		for row := 3; row >= 1; row-- {
			for range 120 {
				g.cycle(1)
			}
			_, values, bars := g.debugRows()
			if bars[row] != 100 || row < 3 && values[row] != "Infinite" {
				t.Fatal(row, bars, values)
			}
			if row < 3 {
				g.cycle(-1)
				if row == 1 && v.Altitude != 400 || row == 2 && v.Range != 500 {
					t.Fatal(*v)
				}
				g.cycle(1)
			}
			g.move(-1)
		}
		if v.Altitude != 0 || v.Range != 0 || v.Percent != 200 {
			t.Fatal(*v)
		}
		labels, _, _ := g.debugRows()
		g.row = len(labels) - 2
		saved := g.surfacePreview
		g.cycle(1)
		if !g.surfacePreview.original {
			t.Fatal("no bypass")
		}
		g.cycle(-1)
		if g.surfacePreview != saved {
			t.Fatal("preview lost tuning")
		}
		g.move(1)
		if !g.debugAction() || g.surfacePreview != initial {
			t.Fatal("reset")
		}
	}
}
