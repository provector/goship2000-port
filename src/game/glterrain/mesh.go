//go:build !headless || gl1

// Package glterrain prepares immutable indexed terrain from the same world
// bundle used by render3d. There is no simulation or window owner here.
package glterrain

import (
	"fmt"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"math"
	"slices"
)

type Vertex struct {
	XYZ   [3]float32
	Word  float32
	Plane [4]float32
}
type mesh struct {
	landingMat          bool
	Start, Size         int
	First, Count, Lines int
	Radius              float64
	Cells               []placement
}
type Stats struct {
	World                                                                                            string
	Definitions, Placements, Meshes, Models, Scenery, Vegetation, SceneryMeshes                      int
	SourceVertices, ExpandedVertices, Faces, Triangles, ExpandedTriangles, Segments, Materials       int
	Concave, Warped, Collinear, Repeated, TwoSided, Degenerate, Unsupported, Feedback, Memory, Doors int
	Min, Max                                                                                         [3]int
	Discs, Anchored, Slope, Structures                                                               int
	PeakCellTriangles, VBO, EBO, InstanceBytes                                                       int
	Examples                                                                                         []string
}
type Terrain struct {
	// Ordered source contours, one row per feedback polygon, before triangulation.
	contours [][6][4]float32
	actors   actorSet
	refs     []int // only populated by the local actor compiler
	sine     []int16
	witness  []int
	static   *staticWorld
	Stats    Stats
	Vertices []Vertex
	Indices  []uint32
	parts    []mesh
	grid     [4096]int
	visible  []placement
}

func (s *Stats) warn(g *world.Geometry, p *world.Primitive, reason string) {
	if len(s.Examples) < 8 {
		s.Examples = append(s.Examples, fmt.Sprintf("%s op=%x ink=%04x %v %s", g.ID, p.Opcode, p.Colour, p.Indices, reason))
	}
}

// Drop the dominant Newell axis. Reject incomplete ears rather than creating
// invented triangles on a failed contour. Integer input keeps signs exact.
type point [3]int64

func triangulate(v []world.Vertex, idx []int, s *Stats) ([]int, []uint32) {
	a := make([]point, 0, len(idx))
	src := make([]int, 0, len(idx))
	for _, i := range idx {
		p := point{int64(v[i][0]), int64(v[i][1]), int64(v[i][2])}
		if len(a) > 0 && p == a[len(a)-1] {
			s.Repeated++
			continue
		}
		a = append(a, p)
		src = append(src, i)
	}
	n := len(a)
	if n > 1 && a[n-1] == a[0] {
		s.Repeated++
		n--
		a = a[:n]
		src = src[:n]
	}
	if n < 3 {
		return nil, nil
	}
	var normal point
	for i, p := range a {
		q := a[(i+1)%n]
		for j := range 3 {
			normal[j] += (p[(j+1)%3] - q[(j+1)%3]) * (p[(j+2)%3] + q[(j+2)%3])
		}
	}
	d := 0
	for j := 1; j < 3; j++ {
		if math.Abs(float64(normal[j])) > math.Abs(float64(normal[d])) {
			d = j
		}
	}
	if normal[d] == 0 {
		return nil, nil
	}
	for _, p := range a {
		var dot int64
		for j := range 3 {
			dot += (p[j] - a[0][j]) * normal[j]
		}
		if dot != 0 {
			s.Warped++
			break
		}
	}
	x, y := (d+1)%3, (d+2)%3
	if normal[d] < 0 {
		x, y = y, x
	}
	cross := func(i, j, k int) int64 {
		p, q, r := a[i], a[j], a[k]
		return (q[x]-p[x])*(r[y]-p[y]) - (q[y]-p[y])*(r[x]-p[x])
	}
	ring := make([]int, n)
	concave := false
	for i := range n {
		ring[i] = i
		if cross((i+n-1)%n, i, (i+1)%n) < 0 {
			concave = true
		}
	}
	if concave {
		s.Concave++
	}
	out := make([]uint32, 0, (n-2)*3)
	for len(ring) > 2 {
		n = len(ring)
		for k, b := range ring {
			i, j := ring[(k+n-1)%n], ring[(k+1)%n]
			sign := cross(i, b, j)
			if sign < 0 {
				continue
			}
			if sign == 0 {
				s.Collinear++
			} else {
				blocked := false
				for _, p := range ring {
					if p != b && p != i && p != j && cross(i, b, p) >= 0 && cross(b, j, p) >= 0 && cross(j, i, p) >= 0 {
						blocked = true
						break
					}
				}
				if blocked {
					continue
				}
				out = append(out, uint32(i), uint32(b), uint32(j))
			}
			ring = slices.Delete(ring, k, k+1)
			break
		}
		if n == len(ring) {
			return src, nil
		}
	}
	return src, out
}
func vertex(g *world.Geometry, i int, w uint16, p world.Plane) Vertex {
	v := g.Vertices[i]
	return Vertex{[3]float32{float32(v[0]), float32(v[1]), float32(v[2])}, float32(w), [4]float32{float32(p[0]), float32(p[1]), float32(p[2]), float32(p[3])}}
}
func (t *Terrain) compile(g *world.Geometry, inks map[uint16]bool) mesh {
	m := mesh{Start: len(t.Vertices), First: len(t.Indices)}
	s := &t.Stats
	s.SourceVertices += len(g.Vertices)
	for _, v := range g.Vertices {
		var l float64
		for i, x := range v {
			l += float64(x) * float64(x)
			s.Min[i] = min(s.Min[i], int(x))
			s.Max[i] = max(s.Max[i], int(x))
		}
		m.Radius = max(m.Radius, math.Sqrt(l))
	}
	var lines []uint32
	var paint []int
	var marking bool
	// Classify whole source faces, then tag only after depth ownership is resolved.
	type groundSpan struct{ start, end, role int }
	var surfaces []groundSpan
	var visit func(world.Group, world.Plane, string)
	visit = func(group world.Group, plane world.Plane, path string) {
		if p := group.Primitive; p != nil {
			s.Faces++
			// Some BSP groups mix planar paint and ramps. Admit complete
			// primitives, never just the vertices that happen to touch a plane.
			start := len(t.Vertices)
			defer func() {
				if plane == (world.Plane{}) || p.Opcode == 1 || p.Colour == 0 || p.Colour == 65535 {
					return
				}
				axis := -1
				for i, v := range plane[:3] {
					if v != 0 {
						if axis >= 0 {
							return
						}
						axis = i
					}
				}
				if axis < 0 {
					return
				}
				for _, v := range t.Vertices[start:] {
					if v.Word >= 65535 || v.XYZ[axis] != t.Vertices[start].XYZ[axis] || math.Abs(float64(plane[axis])*float64(v.XYZ[axis])+float64(plane[3])) > 8192 {
						return
					}
				}
				for i := start; i < len(t.Vertices); i++ {
					paint = append(paint, i)
				}
				marking = marking || p.Opcode&128 != 0
			}()
			inks[p.Colour] = true
			if plane == (world.Plane{}) {
				s.TwoSided++
			}
			base := uint32(len(t.Vertices))
			switch {
			case p.Opcode&128 != 0:
				for j, i := range p.Indices {
					if j == 1 && p.Opcode == 0x82 {
						break
					}
					next := p.Indices[(j+1)%len(p.Indices)]
					for _, k := range []int{i, next} {
						lines = append(lines, uint32(len(t.Vertices)))
						if t.refs != nil {
							t.refs = append(t.refs, k)
						}
						t.Vertices = append(t.Vertices, vertex(g, k, uint16(byte(p.Colour))*257, plane))
					}
					s.Segments++
				}
			case p.Opcode == 1:
				if len(p.Indices) != 1 {
					s.Unsupported++
					return
				}
				// Negative word reserves a camera-facing circle. No point-size limit.
				for _, q := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
					if t.refs != nil {
						t.refs = append(t.refs, p.Indices[0])
					}
					v := vertex(g, p.Indices[0], p.Colour, world.Plane{})
					if r.FoliagePattern(g.CompactCallback, *p) {
						v.Word += 5 * 65536
					}
					v.Word = -1 - v.Word
					v.Plane = [4]float32{q[0], q[1], float32(p.Radius), 0}
					t.Vertices = append(t.Vertices, v)
				}
				m.Radius += float64(p.Radius) * 8
				t.Indices = append(t.Indices, base, base+1, base+2, base, base+2, base+3)
				s.Triangles += 2
				s.Discs++
			default:
				switch {
				case p.Colour == 0 || p.Colour == 65535:
					s.Feedback++
				case p.Colour < 256:
					s.Memory++
				case byte(p.Colour) == 0:
					s.Doors++
				}
				src, indices := triangulate(g.Vertices, p.Indices, s)
				if len(indices) == 0 {
					if src == nil {
						s.Degenerate++
					} else {
						s.Unsupported++
					}
					s.warn(g, p, "no complete triangulation")
				} else {
					// Exact integer in the existing float attribute. Scenery using
					// the same colour word must not inherit a terrain role.
					var role float32
					if r.FoliagePattern(g.CompactCallback, *p) {
						role = 5
					}
					switch r.StaticRole(g.ID, path, p) {
					case r.GroundContactPad:
						// The registered half-ink landing mat, never the pad paint.
						// Role 7's memory operation is disjoint (high byte zero).
						role = 7
						m.landingMat = true
					case r.EUROBrownGround, r.EUROFallbackGround:
						role = 1
						if p.Colour == 0x85 {
							role = 3
						}
					case r.RaisedPHILGround:
						role = 2
					case r.EUROFieldSide:
						role = 3
					case r.EUROFieldTop:
						role = 4
					}
					if r.DisplayFeedback(g, *p, true) {
						role = 6
					}
					if r.DisplayFeedback(g, *p, false) {
						role = 7
					}
					if role == 0 {
						if tag := groundRole(g, p); tag != 0 {
							surfaces = append(surfaces, groundSpan{start, start + len(src), tag})
						}
					}
					extra := 65536 * role
					if (role == 1 || role == 2 || role == 6) && len(src) <= 6 && len(t.contours) < 1024 {
						// Encode row and role in the unused bits of this single-ink word.
						extra = float32(1<<22 | int(role)<<18 | len(t.contours)<<8)
						var contour [6][4]float32
						for j := range contour {
							v := g.Vertices[src[min(j, len(src)-1)]]
							contour[j] = [4]float32{float32(v[0]), float32(v[1]), float32(v[2]), 1}
						}
						t.contours = append(t.contours, contour)
					}
					for _, i := range src {
						if t.refs != nil {
							t.refs = append(t.refs, i)
						}
						v := vertex(g, i, p.Colour, plane)
						v.Word += extra
						// Compact foliage is filled to its rounded endpoints.
						// Reuse the polygon vertices in the mesh line batch to
						// preserve one-pixel strokes and collapsed leaf triangles.
						if plane == (world.Plane{}) && (g.CompactCallback == 1 || g.CompactCallback == 4) {
							n := uint32(len(t.Vertices)) - base
							lines = append(lines, base+n, base+(n+1)%uint32(len(src)))
							s.Segments++
							v.Word += 1 << 23
						}
						t.Vertices = append(t.Vertices, v)
					}
					for _, i := range indices {
						t.Indices = append(t.Indices, base+i)
					}
					s.Triangles += len(indices) / 3
				}
			}
		}
		for i, c := range group.Children {
			visit(c, plane, fmt.Sprintf("%s/children/%d", path, i))
		}
	}
	if len(g.Children) == 0 {
		for i, gr := range g.DirectGroups {
			visit(gr, world.Plane{}, fmt.Sprintf("direct_groups/%d", i))
		}
	} else {
		var walk func(int)
		walk = func(i int) {
			if i == 255 || i < 0 || i >= len(g.Children) {
				return
			}
			walk(g.Children[i][1])
			if i < len(g.PlaneGroups) {
				gr := g.PlaneGroups[i]
				var p world.Plane
				if !gr.TwoSided {
					p = g.Planes[i]
				}
				first := len(t.Vertices)
				paint = paint[:0]
				marking = false
				visit(gr, p, fmt.Sprintf("plane_groups/%d", i))
				if marking && len(paint) >= 5 && len(paint) < len(t.Vertices)-first {
					for _, idx := range paint {
						t.Vertices[idx].Word += sharedDepth
					}
				}
				if gr.TwoSided && i < len(g.Planes) {
					markDoubleSidedPaint(t.Vertices[first:], g.Planes[i])
				}
			}
			walk(g.Children[i][0])
		}
		walk(g.Root)
	}
	m.Count = len(t.Indices) - m.First
	m.Lines = len(lines)
	t.Indices = append(t.Indices, lines...)
	for _, span := range surfaces {
		for i := span.start; i < span.end; i++ {
			if t.Vertices[i].Word < 65535 {
				t.Vertices[i].Word += float32(span.role << 16)
			}
		}
	}
	m.Size = len(t.Vertices) - m.Start
	return m
}
func Build(b *world.Bundle, id string) *Terrain {
	w := b.Worlds[id]
	t := &Terrain{sine: b.Sine, Stats: Stats{World: id, Definitions: len(w.Cells), Placements: len(w.Grid), Models: len(b.Models)}, visible: make([]placement, 0, len(w.Grid))}
	s := &t.Stats
	inks := map[uint16]bool{}
	used := map[string]int{}
	scenery := map[string]bool{}
	for i, num := range w.Grid {
		c := w.Cells[num]
		g := b.Geometries[c.Geometry]
		k, seen := used[c.Geometry]
		if !seen {
			k = len(t.parts)
			used[c.Geometry] = k
			t.parts = append(t.parts, t.compile(g, inks))
		}
		t.grid[i] = k
		s.ExpandedVertices += len(g.Vertices)
		s.ExpandedTriangles += t.parts[k].Count / 3
		s.PeakCellTriangles = max(s.PeakCellTriangles, t.parts[k].Count/3)
		for _, a := range c.Attachments {
			for _, p := range a.Placements {
				s.Scenery++
				scenery[p.Geometry] = true
				if q := b.Geometries[p.Geometry]; q != nil && q.Generator != nil {
					s.Vegetation++
				}
			}
		}
	}
	s.Meshes = len(used)
	s.Materials = len(inks)
	s.SceneryMeshes = len(scenery)
	s.VBO = len(t.Vertices) * 32
	s.EBO = len(t.Indices) * 4
	s.InstanceBytes = len(w.Grid) * 16
	return t
}

// SoftwareReference keeps the accepted rasterizer intact. Strip only optional
// attachments from a private copy of cell records. Shared meshes are read-only.
func SoftwareReference(b *world.Bundle) (*r.Renderer, error) {
	copyBundle := *b
	copyBundle.Worlds = map[string]*world.World{}
	for id, w := range b.Worlds {
		x := *w
		x.Cells = slices.Clone(w.Cells)
		for i := range x.Cells {
			x.Cells[i].Attachments = nil
		}
		copyBundle.Worlds[id] = &x
	}
	return r.New(&copyBundle)
}
