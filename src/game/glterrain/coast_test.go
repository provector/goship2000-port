//go:build !headless || gl1

package glterrain

import "testing"

func TestCoastMask(t *testing.T) {
	m := Terrain{parts: []mesh{{Count: 3}, {First: 3, Count: 3}}, Indices: []uint32{0, 1, 2, 3, 4, 5}}
	for _, word := range []float32{0x1212, 0x8989} {
		for _, v := range [][3]float32{{-4096, 0, -4096}, {4096, 0, -4096}, {-4096, 0, 4096}} {
			m.Vertices = append(m.Vertices, Vertex{XYZ: v, Word: word})
		}
	}
	m.grid[4095] = 1
	m.appendCoast()
	if m.contours[0][0][0] != 65535 || m.contours[2][3][3] != 0 || m.contours[6+4095/24][3][3] != 3 || m.contours[3][0][0] != 0 {
		t.Fatal("shoreline coverage")
	}
}
