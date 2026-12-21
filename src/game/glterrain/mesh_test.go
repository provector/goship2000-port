//go:build !headless || gl1

package glterrain

import (
	"encoding/json"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/world"
	"maps"
	"os"
	"slices"
	"testing"
)

func TestContour(t *testing.T) {
	v := []world.Vertex{{0, 0, 0}, {4, 0, 0}, {4, 0, 4}, {2, 0, 1}, {0, 0, 4}}
	for _, a := range [][]int{{0, 1, 1, 2, 3, 4, 0}, {4, 3, 2, 1, 0}} {
		var s Stats
		src, idx := triangulate(v, a, &s)
		if len(idx) != 9 || s.Concave != 1 {
			t.Fatal(src, idx, s)
		}
		area := 0
		for i := 0; i < len(idx); i += 3 {
			x, y, z := v[src[idx[i]]], v[src[idx[i+1]]], v[src[idx[i+2]]]
			d := int((y[0]-x[0])*(z[2]-x[2]) - (y[2]-x[2])*(z[0]-x[0]))
			area += max(d, -d)
		}
		if area != 20 {
			t.Fatal(area)
		}
	}
}
func TestInventory(t *testing.T) {
	root := os.Getenv("GS2000_TEST_MISSIONS")
	if root == "" {
		t.Skip("prepared bundle required")
	}
	b, e := assets.LoadWorldAssets(root)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range slices.Sorted(maps.Keys(b.Worlds)) {
		m := Build(b, id)
		if m.Stats.Placements != 4096 || len(m.Vertices) == 0 {
			t.Fatal(m.Stats)
		}
		for _, i := range m.Indices {
			if int(i) >= len(m.Vertices) {
				t.Fatal(id, i)
			}
		}
		row, _ := json.Marshal(m.Stats)
		t.Log(string(row))
	}
}
