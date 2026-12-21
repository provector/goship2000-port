//go:build !headless || gl1

package glterrain

import (
	"os"
	"testing"

	"gunship2000-assets/game/assets"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
)

func TestLayeredActorPaint(t *testing.T) {
	// A new fill on the same axial plane can have a different triangulation.
	// A collinear sample with a mismatched normal, separated parallel layer, or single ink must keep native depth.
	for _, tc := range []struct {
		name       string
		normal     [4]float32
		delta, ink float32
		shared     bool
	}{
		{"overlay", [4]float32{-1, 0, 0, -16}, 0, 12, true},
		{"slope", [4]float32{-1, 1, 0, -16}, 0, 12, false},
		{"separate", [4]float32{-1, 0, 0, -16}, 1, 12, false},
		{"remap", [4]float32{-1, 0, 0, -16}, 0, 65535, false},
		{"ordinary", [4]float32{-1, 0, 0, -16}, 0, 11, false},
	} {
		var v [6]Vertex
		for i := range v {
			v[i] = Vertex{XYZ: [3]float32{-16, float32(i), 2}, Word: 11, Plane: tc.normal}
		}
		for i := 3; i < len(v); i++ {
			v[i].XYZ[0] += tc.delta
			v[i].Word = tc.ink
		}
		markLayeredPlanes(v[:])
		for _, u := range v {
			if (u.Word >= sharedDepth) != tc.shared {
				t.Errorf("%s unexpected depth tag %v", tc.name, u)
			}
		}
	}
}

func TestCobraSidePaint(t *testing.T) {
	path := os.Getenv("GS2000_TEST_MISSIONS")
	if path == "" {
		t.Skip("requires prepared missions")
	}
	b, e := assets.LoadWorldAssets(path)
	if e != nil {
		t.Fatal(e)
	}
	g := b.Geometries[b.Models[123]]
	mesh := compileActor(r.DisplayActor{Geometry: g}, r.Instance{ModelID: 123})
	for _, side := range []float32{-16, 16} {
		for _, word := range []int{0x6868, 0x5454} {
			count := 0
			for _, v := range mesh.vertices {
				if v.XYZ[0] == side && int(v.Word) == sharedDepth+word {
					count++
				}
			}
			if count < 5 {
				t.Errorf("side %g ink %#04x has only %d shared-depth vertices", side, word, count)
			}
		}
	}
}

func TestLayeredSlope(t *testing.T) {
	v := []Vertex{}
	for i, xyz := range [][3]float32{{0, 0, 0}, {1, 1, 0}, {1, 1, 5}, {1, 1, 5}, {0, 0, 0}, {0, 0, 5}} {
		v = append(v, Vertex{XYZ: xyz, Word: float32(500 + i/3), Plane: [4]float32{-11584, 11584, 0, 0}})
	}
	separate := append([]Vertex(nil), v...)
	separate[5].XYZ[1]++
	markLayeredPlanes(v)
	markLayeredPlanes(separate)
	for i, u := range v {
		if u.Word < sharedDepth || separate[i].Word >= sharedDepth {
			t.Fatal(i, u)
		}
	}
}

func TestTwoSidedLayerVisibility(t *testing.T) {
	var v [6]Vertex
	for i := range v {
		v[i].XYZ = [3]float32{float32(i % 3), float32(i % 2), -12}
		v[i].Word = 500 + float32(i/3)
	}
	markDoubleSidedPaint(v[:], world.Plane{0, 0, -16383, -196608})
	for _, u := range v {
		if int(u.Word)&(sharedDepth|bothSides) != sharedDepth|bothSides {
			t.Fatal("missing paint or back visibility", u)
		}
	}
}

func TestLayeredTriangleStroke(t *testing.T) {
	var group []Vertex
	for i, xyz := range [][3]float32{{0, 0, 0}, {0, 10, 0}, {10, 0, 0}, {1, 1, 0}, {1, 8, 0}} {
		ink := float32(12)
		if i >= 3 {
			ink = 14
		}
		group = append(group, Vertex{XYZ: xyz, Plane: [4]float32{0, 0, 16383, 0}, Word: ink})
	}
	markLayeredPlanes(group)
	for _, v := range group {
		if int(v.Word)&sharedDepth == 0 {
			t.Fatal(v)
		}
	}
}
