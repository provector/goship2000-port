package render3d

import (
	"bytes"
	"gunship2000-assets/game/world"
	"image/color"
	"math"
	"testing"
)

func TestStylePairs(t *testing.T) {
	for pad := 0; pad < 8; pad++ {
		n := 65536 + pad
		a, b, s := make([]byte, n), make([]byte, n), make([]byte, n)
		dst := make([]byte, pad+n)
		for i := range a {
			v, token := byte(i>>8), byte(i)
			a[i], b[i] = v, token
			if v == byte(SurfaceFallback84) || v == 0x5c || v == 0x59 || (v >= byte(brownPadWriteSpan) && v < byte(ochrePadWriteSpan)) {
				token = v
			}
			if token != 1 {
				s[i] = token
			}
		}
		mergeStyle(dst[pad:], b, a)
		if !bytes.Equal(dst[pad:], s) {
			t.Fatal(pad)
		}
	}
	for _, v := range []byte{0, 1, 0x59, 0x5c} {
		for n := 0; n < 40; n++ {
			d := bytes.Repeat([]byte{77}, n+2)
			mergeStyle(d[1:n+1], bytes.Repeat([]byte{1}, n), bytes.Repeat([]byte{v}, n))
			if d[0] != 77 || d[n+1] != 77 {
				t.Fatal("overrun")
			}
			for _, k := range d[1 : n+1] {
				if v < 2 && k != 0 || v > 1 && k != v {
					t.Fatal(v, k)
				}
			}
		}
	}
}
func TestShallowRows(t *testing.T) {
	var got, want spans
	for x := -256; x <= 256; x++ {
		for dy := 0; dy <= 90; dy++ {
			a, b := Point{300, 0}, Point{300 + x, dy}
			got.reset(0, dy)
			want.reset(0, dy)
			got.edge(a, b)
			visitLine(a, b, want.add)
			for i := 0; i <= dy; i++ {
				if got.left[i] != want.left[i] || got.right[i] != want.right[i] {
					t.Fatal(x, dy, i)
				}
			}
		}
	}
}
func TestAtmosphereOwnership(t *testing.T) {
	s := Scene{Resolution: "800x600", View: FullView()}
	f := frame{scene: s, view: s.rasterView(), dst: make([]byte, s.TargetPixels()), terrain: 5}
	h := &atmosphereBuffer{}
	f.haze = h
	h.begin(&f, 40)
	f.setDepth(constantDepth(20000))
	h.span(0, 0, 31, 0x1111)
	f.setDepth(constantDepth(8))
	h.span(0, 0, 15, 0x2200)
	h.span(0, 16, 19, 0xffff)
	h.span(0, 20, 23, 0)
	h.span(0, 24, 31, 0x1111)
	door := sourceScreenDoorSpan(0, 0, h.layout.LogicalX[15], 1)
	for i, b := range h.band[:32] {
		written := i >= 24 || i <= 15 && door.writes(h.layout.LogicalX[i])
		if (b == 0) != written {
			t.Fatal(i, b)
		}
	}
	pal := make(color.Palette, 256)
	for i := range pal {
		pal[i] = color.Gray{Y: byte(i)}
	}
	for i := 0; i < 8; i++ {
		pal[155] = color.Gray{Y: byte(i)}
		lut := h.lookup(pal, 34)
		for k := range lut.ink {
			for j, v := range lut.ink[k] {
				if k == 0 && int(v) != j || v >= 154 && v < 160 && int(v) != j {
					t.Fatal(i, j, k, v)
				}
			}
		}
	}
	for _, level := range []int{0, 1, 2, 3, 4, 5, 6, 7} {
		f.terrain = level
		for _, v := range []Visibility{Good, Limited, Poor} {
			h.begin(&f, map[Visibility]int{Good: 80, Limited: 60, Poor: 40}[v])
			f.setDepth(constantDepth(atmosphereRange * h.start / 4))
			if h.sample(h.cx, h.cy) != 0 {
				t.Fatal(v)
			}
			f.setDepth(constantDepth(atmosphereRange / 4))
			if h.sample(h.cx, h.cy) != 15 {
				t.Fatal(v)
			}
		}
	}
}
func TestAnchoredCrownRotation(t *testing.T) {
	for yaw := 0; yaw <= 360; yaw++ {
		a := uint16(math.Round(float64(yaw) * 65536 / 360))
		m := floatRotation([3]uint16{0, a, 0}, [3]float64{}, true)
		v := transformFloat(128, 0, 64, m)
		si, co := math.Sincos(float64(a) * 2 * math.Pi / 65536)
		if math.Abs(co*v[0]*8-si*v[2]*4-128) > 1e-8 || math.Abs(si*v[0]*8+co*v[2]*4-64) > 1e-8 {
			t.Fatal(yaw)
		}
	}
	if supportedCluster(&world.Geometry{}, &world.Placement{Position: world.Vertex{4096, 0, 0}}, nil) {
		t.Fatal("crossing")
	}
}

func TestTreeSupportRequiresWholeCluster(t *testing.T) {
	g := &world.Geometry{Generator: &world.Generator{ClusterDeltas: [][2]int16{{16, 0}, {-4, 2}, {16, 2}, {-8, -4}}}}
	for _, q := range []struct {
		p  world.Vertex
		ok bool
	}{{world.Vertex{}, true}, {world.Vertex{0, 1, 0}, false}, {world.Vertex{3900, 0, 0}, false}, {world.Vertex{0, 0, 4090}, false}} {
		if supportedCluster(&world.Geometry{}, &world.Placement{Position: q.p}, g) != q.ok {
			t.Fatal(q.p)
		}
	}
}
