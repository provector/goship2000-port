package render3d

import (
	"slices"
	"testing"
)

func TestD2Rings(t *testing.T) {
	prev := append(append([]cellOffset{}, outerCells...), innerCells...)
	for level, order := range displayOrders[1:] {
		k := level + 3
		if len(order) != (2*k+1)*(2*k+1) || !slices.Equal(order[len(order)-len(prev):], prev) {
			t.Fatal(k, "inner order")
		}
		seen := map[cellOffset]bool{}
		for i, q := range order {
			radius := max(q.x, -q.x, q.z, -q.z)
			if seen[q] || radius > k || i < 8*k && radius != k {
				t.Fatal(k, q)
			}
			seen[q] = true
		}
		prev = order
	}
}
func TestD2Registration(t *testing.T) {
	f := frame{objects: 5}
	f.scene.Camera.H0 = 32 * 8192
	f.scene.Camera.H1 = 32 * 8192
	for _, dx := range []int{-49152, -32769, 32768, 49152} {
		for _, dz := range []int{-49152, 49152} {
			p := Pose{H0: uint32(32*8192 + dx), H1: uint32(32*8192 + dz)}
			idx, v, ok := f.register(p)
			if !ok || idx != CellIndex(p.H0, p.H1) || int(v[0])+4096+(idx%64-32)*8192 != dx || int(v[2])+4096+(31-idx/64)*8192 != dz {
				t.Fatal(dx, dz, idx, v)
			}
		}
	}
	if _, _, ok := f.register(Pose{H0: 64 * 8192}); ok {
		t.Fatal("wrapped edge")
	}
}
