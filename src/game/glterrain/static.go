//go:build !headless || gl1

package glterrain

import (
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"math"
	"strings"
)

const Entire = 9

// Exactly representable local offset followed by the packed grid owner.
type placement [4]float32
type attachment struct {
	p             placement
	mesh, distant int
}
type staticWorld struct {
	cells      [4096][]attachment
	structures map[int]int
	objects    int
}

// BuildStatic is a mission resource. The grid indexes shared definitions,
// including all repeated attachments. Mission placements remain live.
func BuildStatic(b *world.Bundle, s r.Scene) *Terrain {
	t := Build(b, s.World)
	w := b.Worlds[s.World]
	a := &staticWorld{structures: make(map[int]int)}
	t.static = a
	inks := map[uint16]bool{}
	parts := map[string]int{}
	part := func(id string) int {
		if k, ok := parts[id]; ok {
			return k
		}
		g := b.Geometries[id]
		if g == nil {
			return -1
		}
		k := len(t.parts)
		parts[id] = k
		if g.Generator != nil {
			g = cluster(g)
		}
		m := t.compile(g, inks)
		markLayeredPlanes(t.Vertices[m.Start : m.Start+m.Size])
		t.parts = append(t.parts, m)
		return k
	}
	defs := make([][]attachment, len(w.Cells))
	for i, cell := range w.Cells {
		ground := b.Geometries[cell.Geometry]
		for _, group := range cell.Attachments {
			for j := range group.Placements {
				p := &group.Placements[j]
				v := p.Position
				k := part(p.Geometry)
				if k < 0 {
					t.Stats.Unsupported++
					continue
				}
				if g := b.Geometries[p.Geometry]; g.Generator != nil {
					if r.AnchoredCluster(ground, p, g) {
						t.Stats.Anchored++
					} else {
						// Keep the five original crowns. Where the flat template is
						// unsupported fit individual roots to valid local height regions.
						t.Stats.Slope++
						q := cluster(g)
						for n := 0; n < len(q.Vertices); n += 5 {
							tip := q.Vertices[n]
							x, z := v[0]+tip[0], v[2]+tip[2]
							if x < -4096 || x >= 4096 || z < -4096 || z >= 4096 {
								continue
							}
							if h, e := world.RegionHeight(ground.Heights, x, z, 32000); e == nil {
								for m := n; m < n+5; m++ {
									q.Vertices[m][1] += h - v[1]
								}
							}
						}
						k = len(t.parts)
						t.parts = append(t.parts, t.compile(q, inks))
					}
				}
				defs[i] = append(defs[i], attachment{placement{float32(v[0]), float32(v[1]), float32(v[2]), 0}, k, part(p.DistantGeometry)})
			}
		}
	}
	for i, k := range w.Grid {
		a.cells[i] = defs[k]
	}
	for _, in := range s.Instances {
		if fixed(in) && in.ModelID < len(b.Models) {
			if k := part(b.Models[in.ModelID]); k >= 0 {
				a.structures[in.ModelID] = k
				t.Stats.Structures++
			}
		}
	}
	t.appendCoast()
	t.Stats.VBO = len(t.Vertices) * 32
	t.Stats.EBO = len(t.Indices) * 4
	t.Stats.InstanceBytes = (4096 + t.Stats.Scenery + max(len(s.Instances), 1024)) * 16
	t.visible = make([]placement, 0, t.Stats.InstanceBytes/16)
	return t
}

func fixed(in r.Instance) bool {
	return strings.HasPrefix(in.ID, "mission-row-") && in.ModelID >= 0 && in.GeometryID == "" && in.Callback == 0 && !in.Oriented && !in.Impact && !in.Explosion && in.MutableModel == nil && in.GraphChild == nil
}

func cluster(g *world.Geometry) *world.Geometry {
	q := *g
	sh := g.Generator.Shifts
	x, y, z := int16(1<<sh[1]), int16(1<<sh[0]), int16(1<<sh[2])
	q.Vertices = []world.Vertex{{0, y, 0}, {x, 0, z}, {x, 0, -z}, {-x, 0, z}, {-x, 0, -z}}
	for _, d := range g.Generator.ClusterDeltas {
		for _, v := range q.Vertices[len(q.Vertices)-5:] {
			v[0] += int16(d[0]) * 8
			v[2] += int16(d[1]) * 4
			q.Vertices = append(q.Vertices, v)
		}
	}
	return &q
}

func (t *Terrain) PrepareWorld(s r.Scene, level, objects, w, h int) Batch {
	t.static.objects = min(level, objects)
	return t.Prepare(s, level, w, h)
}

func (t *Terrain) collect(s r.Scene, level int, c *camera, a *Batch) {
	sw := t.static
	cx, cz := int(s.Camera.H0)/8192, int(s.Camera.H1)/8192
	n := sw.objects + 1
	if sw.objects == 0 && int16(s.Camera.Height) > 512 {
		n = 2
	}
	if sw.objects == Entire {
		n = 64
	}
	near := int(s.NearReference)
	if near == 0 {
		near = 4096
		if s.GraphicsOptions&4 != 0 {
			near *= 2
		}
	}
	near <<= s.View.DepthScale
	for z := max(0, cz-n); z <= min(63, cz+n); z++ {
		for x := max(0, cx-n); x <= min(63, cx+n); x++ {
			i := (63-z)*64 + x
			dx, dz := float64(x*8192+4096)-c.eye[0], float64(z*8192+4096)-c.eye[2]
			for _, o := range sw.cells[i] {
				v := o.p
				vx, vz := dx+float64(v[0]), dz+float64(v[2])
				k := o.mesh
				if sw.objects == 0 && (int(math.Abs(vx))/2+int(math.Abs(vz))/2) >= near {
					k = o.distant
				}
				if k < 0 {
					continue
				}
				m := &t.parts[k]
				if c.outside(vx, float64(v[1])-c.eye[1], vz, m.Radius) {
					continue
				}
				v[3] = float32(i)
				m.Cells = append(m.Cells, v)
				a.Objects++
			}
		}
	}
	for _, in := range s.Instances {
		k, ok := sw.structures[in.ModelID]
		if !ok || !fixed(in) || in.H0 >= 524288 || in.H1 >= 524288 {
			continue
		}
		x, z := int(in.H0)/8192, int(in.H1)/8192
		if x < cx-n || x > cx+n || z < cz-n || z > cz+n {
			continue
		}
		m := &t.parts[k]
		if c.outside(float64(in.H0)-c.eye[0], float64(int16(in.Height))-c.eye[1], float64(in.H1)-c.eye[2], m.Radius) {
			continue
		}
		v := placement{float32(in.H0%8192) - 4096, float32(int16(in.Height)), float32(in.H1%8192) - 4096, float32((63-z)*64 + x)}
		m.Cells = append(m.Cells, v)
		a.Structures++
	}
}
