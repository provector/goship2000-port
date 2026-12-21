//go:build !headless || gl1

package glterrain

import (
	"crypto/sha256"
	"fmt"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/world"
	"testing"
)

func TestGroundDetailMasks(t *testing.T) {
	if len(groundMasks) != 256*256*4 || fmt.Sprintf("%x", sha256.Sum256(groundMasks)) != "a840b3c9aca7a4b7784106f68532b79c181e06e66538fb7474e61832a4d82ff3" {
		t.Fatal("reference masks changed")
	}
	if len(surfaceMasks) != 256*256*4 || fmt.Sprintf("%x", sha256.Sum256(surfaceMasks)) != "47c8c67a8068ccf126dd969a76b7e223ea7e4ee833919bbb5868fdb1ac048788" {
		t.Fatal("surface masks changed")
	}
	for _, data := range [][]byte{groundMasks, surfaceMasks} {
		var totals [4]int
		for i, v := range data {
			totals[i%4] += int(v) - 128
		}
		if totals != [4]int{} {
			t.Fatal(totals)
		}
	}
}

func TestGroundDetailOwnership(t *testing.T) {
	g := &world.Geometry{Vertices: []world.Vertex{{0, 0, 0}, {128, 0, 0}, {0, 0, 128}}}
	for _, tc := range []struct {
		id   string
		word uint16
		want int
	}{
		{"world/EURO6/cell/00", 0x8c8c, grass}, {"world/GULF5/cell/01", 0x8c8c, sand},
		{"world/ANTC3/cell/12", 0x8c8c, snow}, {"world/PHIL1/cell/04", 0xbebe, sand},
		{"world/ANTC3/cell/14", 0xf0f0, paving}, {"world/PHIL1/cell/14", 0x8979, grass},
		{"world/GULF5/cell/00", 0x1212, 0}, {"world/EURO6/cell/22", 0x00b7, 0},
		{"world/PHIL1/cell/56", 0x8888, gravel}, {"world/GULF5/cell/39", 0x2727, 0},
		{"world/EURO7/cell/16", 0xe0ef, paving}, {"world/GULF5/cell/09", 0xf287, paving},
		{"world/PHIL1/cell/57", 0xefd2, paving}, {"world/EURO7/cell/01", 0xcfef, paving},
		{"world/ANTC3/cell/00", 0x6061, paving}, {"world/PHIL1/cell/57", 0x0e0e, 0},
		{"model/131", 0xec00, 0}, {"model/46", 0xe0eb, 0}, {"world/EURO7/cell/16", 0xf7f7, 0},
		{"model/46", 0x8c8c, 0}, {"world/EURO6/cell/22", 0x8c8e, grass},
	} {
		g.ID = tc.id
		p := world.Primitive{Opcode: 3, Colour: tc.word, Indices: []int{0, 1, 2}}
		if got := groundRole(g, &p); got != tc.want {
			t.Fatal(tc, got)
		}
		g.Vertices[2][1] = 1
		want := 0
		switch tc.want {
		case grass, sand, gravel, snow:
			switch g.ID[6:10] {
			case "EURO", "PHIL":
				want = grassHill
			case "GULF":
				want = sandHill
			case "ANTC":
				want = snowHill
			}
		}
		if groundRole(g, &p) != want {
			t.Fatal("slope", tc, want)
		}
		g.Vertices[2][1] = 0
		p.Opcode |= 128
		if groundRole(g, &p) != 0 {
			t.Fatal("special", tc)
		}
	}
}

func TestGroundDetailSignals(t *testing.T) {
	g := configuration.SurfaceTuning{Mode: "On", Slopes: true, Altitude: 300, Range: 300, Percent: 100}
	w := configuration.SurfaceTuning{Mode: "Sunlit", Percent: 75}
	var a Batch
	apply := func(tick float64) { a.Surfaces(g, w, 384, tick, 18, 12000, 13, "DAY") }
	apply(0)
	if a.detail[0] != 300 || a.detail[3] != 0 || a.detail[4] != 1 || a.detail[5] != 1 || a.detail[6] != 2 || a.detail[11] != .75 {
		t.Fatal(a.detail)
	}
	stationary := a.detail
	apply(1000)
	if a.detail != stationary {
		t.Fatal("wind moved static water")
	}
	w.Motion = true
	apply(1000)
	moving := a.detail
	if moving == stationary {
		t.Fatal("missing wind")
	}
	apply(1000)
	if moving != a.detail {
		t.Fatal("paused drift")
	}
	g.Altitude = 0
	g.Mode = "Off"
	w.Mode = "Pattern"
	apply(12)
	if a.detail[3] != .122 || a.detail[4] != 2 || a.detail[6] != 1 || a.detail[7] != 0 || a.detail[12] != 0 {
		t.Fatal(a.detail)
	}
	w.Percent = 0
	g.Disabled = true
	apply(5)
	if a.detail != [20]float32{} {
		t.Fatal("disabled", a.detail)
	}
	g.Disabled = false
	w.Percent = 100
	a.panel = true
	apply(5)
	if a.detail != [20]float32{} {
		t.Fatal("MFD")
	}
	a.panel = false
	a.portrait = true
	apply(5)
	if a.detail != [20]float32{} {
		t.Fatal("portrait")
	}
}

func TestGroundDetailInfields(t *testing.T) {
	for _, tc := range []struct {
		id   string
		word uint16
		role int
	}{
		{"world/EURO6/cell/27", 0x278c, grass}, {"world/EURO8/cell/27", 0x6585, grass},
		{"world/EURO9/cell/52", 0x8b2a, grass}, {"world/GULF3/cell/07", 0x7274, sand},
		{"world/GULF2/cell/38", 0xbcf9, gravel}, {"world/GULF3/cell/35", 0xd87b, gravel},
	} {
		g := &world.Geometry{ID: tc.id, Vertices: []world.Vertex{{0, 0, 0}, {128, 0, 0}, {128, 0, 128}, {0, 0, 128}}}
		p := world.Primitive{Opcode: 4, Colour: tc.word, Indices: []int{0, 1, 2, 3}}
		if groundRole(g, &p) != tc.role {
			t.Fatal(tc)
		}
		g.Vertices[0][1] = 1
		if groundRole(g, &p) != 0 {
			t.Fatal("not level", tc)
		}
	}
}

func TestReliefPairs(t *testing.T) {
	g := &world.Geometry{Vertices: []world.Vertex{{0, 0, 0}, {300, 100, 0}, {0, 100, 300}}}
	for _, tc := range []struct {
		id   string
		ink  uint16
		want int
	}{
		{"world/GULF5/cell/03", 0x8af4, 2}, {"world/GULF3/cell/00", 0xb6f0, 2},
		{"world/EURO6/cell/00", 0xf2d4, 1}, {"world/EURO7/cell/03", 0xf1f3, 1},
		{"world/EURO8/cell/00", 0xf0b6, 1}, {"world/EURO7/cell/01", 0xe0eb, 0},
		{"world/GULF5/cell/37", 0x87f2, 0}, {"world/GULF5/cell/37", 0xb7f2, 0},
		{"world/PHIL1/cell/02", 0xf000, 0}, {"world/ANTC1/cell/01", 0xf2d4, 0},
		{"world/EURO6/cell/02", 0x0080, 0}, {"model/34", 0xf2d4, 0},
	} {
		g.ID = tc.id
		p := world.Primitive{Opcode: 3, Colour: tc.ink, Indices: []int{0, 1, 2}}
		if got := groundRole(g, &p); got != tc.want {
			t.Fatalf("%+v got %d", tc, got)
		}
	}
}
