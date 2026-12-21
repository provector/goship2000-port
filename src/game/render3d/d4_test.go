package render3d

import (
	"bytes"
	"testing"

	"gunship2000-assets/game/world"
)

// A callback forces the full-height path. It must agree even after a
// completely different polygon occupied the same workspace.
func TestOccupiedRows(t *testing.T) {
	for _, res := range []string{"320x200", "640x480", "1280x1024"} {
		s := Scene{Resolution: res}
		b := s.rasterView().Bounds
		w := s.Layout().Width
		clip := func(_ int, a, z Point, b Rect) (Point, Point, bool, int, error) {
			return clipLineTarget(a, z, b, w != Width)
		}
		shapes := [][]Point{
			{{0, b.Top}, {b.Right, b.Top}, {b.Right, b.Bottom}, {0, b.Bottom}},
			{{1, b.Top}, {2, b.Top}, {1, b.Top + 1}}, {{7, 100}, {7, 100}, {7, 100}},
			{{0, 90}, {1, 90}}, {{b.Right, b.Bottom}, {b.Right - 2, b.Bottom}},
			{{-3, 5}, {w + 10, 9}, {12, b.Bottom + 7}}, {{0, 80}, {0, 76}, {0, 86}}, nil,
		}
		var rows spans
		a := bytes.Repeat([]byte{0x65}, s.TargetPixels())
		z := bytes.Clone(a)
		for _, p := range shapes {
			for _, ink := range []uint16{0, 0xffff, 0x7700, 0x4141, 0x3121, 0x24} {
				_, e := rows.fill(a, p, ink, b, 0, nil, nil, nil, nil, 0)
				if e != nil {
					t.Fatal(e)
				}
				_, e = fillPolygonSpans(z, p, ink, b, 0, nil, clip, nil, nil, 0)
				if e != nil || !bytes.Equal(a, z) {
					t.Fatal(res, p, ink, e)
				}
			}
		}
	}
}
func TestSolidSpanTails(t *testing.T) {
	for i := 0; i < 8; i++ {
		for n := 1; n <= 257; n++ {
			a := [272]byte{}
			logicalSpan(a[:], 0, i, i+n-1, 0x7171, 1, nil)
			for j, v := range a {
				if j >= i && j < i+n {
					if v != 0x71 {
						t.Fatal(i, n, j)
					}
				} else if v != 0 {
					t.Fatal("outside", i, n, j)
				}
			}
		}
	}
}
func TestPanelDestination(t *testing.T) {
	r, e := New(tinyBundle())
	if e != nil {
		t.Fatal(e)
	}
	for _, res := range []string{"320x200", "640x480", "800x600", "1280x1024"} {
		for _, fp := range []bool{false, true} {
			for _, zoom := range []uint8{0, 2} {
				s := Scene{Resolution: res, World: "GULF5", FloatingGeometry: fp, Camera: Camera{Pose: Pose{H0: 200000, H1: 200000, Height: 900}}, View: View{Center: Point{135, 118}, Bounds: Rect{86, 89, 181, 160}, DepthScale: zoom}}
				a := make([]byte, s.TargetPixels())
				s.SkyMask = make([]byte, len(a))
				if _, e = r.Draw(s, nil, a); e != nil {
					t.Fatal(e)
				}
				want := s.SkyMask
				s.SkyMask = bytes.Repeat([]byte{0xfe}, len(a))
				d := make([]byte, len(a))
				if _, e = r.DrawPanel(s, nil, d); e != nil {
					t.Fatal(e)
				}
				b, w := s.rasterView().Bounds, s.Layout().Width
				for i, v := range s.SkyMask {
					x, y := i%w, i/w
					if x >= b.Left && x <= b.Right && y >= b.Top && y <= b.Bottom {
						if v != want[i] || a[i] != d[i] {
							t.Fatal(res, fp, zoom, x, y)
						}
					} else if v != 0xfe {
						t.Fatal("mask escaped", x, y)
					}
				}
			}
		}
	}
}
func TestSceneryBoundsAndLOD(t *testing.T) {
	f := frame{view: FullView(), dst: make([]byte, 64000), objectLOD: true}
	tplt := sceneryTemplate{ink: 31}
	f.floatPoints = make([]floatVertex, 8)
	for i := range f.floatPoints {
		f.floatPoints[i] = floatVertex{900, 0, 100}
	}
	if !f.drawScenery(tplt, drawItem{}) || f.stats.OutsideScenery != 1 {
		t.Fatal("offscreen")
	}
	f.floatPoints[0][0] = -900
	if f.drawScenery(tplt, drawItem{}) {
		t.Fatal("long edge")
	}
	f.floatPoints[0][2] = 7
	if f.drawScenery(tplt, drawItem{}) {
		t.Fatal("near plane")
	}
	for i := range f.floatPoints {
		f.floatPoints[i] = floatVertex{0, 0, 500}
	}
	f.floatPoints[0][0] = 5
	if !f.drawScenery(tplt, drawItem{}) || f.stats.ObjectProxies != 1 {
		t.Fatal("short silhouette")
	}
	f.view.DepthScale = 2
	if f.drawScenery(tplt, drawItem{}) {
		t.Fatal("zoom")
	}
	f.view = FullView()
	f.floatPoints = make([]floatVertex, 25)
	for i := range f.floatPoints {
		f.floatPoints[i] = floatVertex{float64(i/5) * 2, 0, 256}
	}
	tplt.trees = true
	if f.drawScenery(tplt, drawItem{}) {
		t.Fatal("object setting affected trees")
	}
	f.vegetationLOD = true
	clear(f.dst)
	if !f.drawScenery(tplt, drawItem{}) || bytes.Count(f.dst, []byte{31}) != 5 {
		t.Fatal("five elements")
	}
	g := world.Geometry{CompactCallback: 3, Vertices: make([]world.Vertex, 8), DirectGroups: make([]world.Group, 9)}
	for i := range g.DirectGroups {
		g.DirectGroups[i].Primitive = &world.Primitive{Opcode: 3, Colour: 0x1010, Indices: []int{1, 2, 3}}
	}
	if _, ok := compileScenery(&g); !ok {
		t.Fatal("template")
	}
	g.DirectGroups[0].Primitive.Opcode = 1
	if _, ok := compileScenery(&g); ok {
		t.Fatal("disc")
	}
}
