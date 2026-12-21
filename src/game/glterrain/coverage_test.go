//go:build !headless || gl1

package glterrain

import (
	"slices"
	"testing"

	"gunship2000-assets/game/world"
)

// A sub-pixel crown can collapse to a line after projection. Use the
// original boundary in that case, never the internal tessellation edges.
func TestCompactCoverage(t *testing.T) {
	g := world.Geometry{Vertices: []world.Vertex{{0, 0, 0}, {6, 0, 0}, {6, 10, 0}, {0, 10, 0}},
		DirectGroups: []world.Group{{Primitive: &world.Primitive{Opcode: 4, Colour: 0x2222, Indices: []int{0, 1, 2, 3}}}}}
	for _, cb := range []int{0, 1, 4, 5} {
		g.CompactCallback = cb
		var terrain Terrain
		m := terrain.compile(&g, map[uint16]bool{})
		if m.Size != 4 || m.Count != 6 {
			t.Fatalf("callback %d lost fill or duplicated vertices: %+v", cb, m)
		}
		var want []uint32
		if cb == 1 || cb == 4 {
			want = []uint32{0, 1, 1, 2, 2, 3, 3, 0}
		}
		if got := terrain.Indices[m.First+m.Count:]; !slices.Equal(got, want) {
			t.Fatalf("callback %d got boundary %v", cb, got)
		}
	}
}
