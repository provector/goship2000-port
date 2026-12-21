//go:build !headless || gl1

package glterrain

import (
	"github.com/ebitengine/purego"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"math"

	"slices"
	"unsafe"
)

// Ordinary actors share one indexed mesh per asset and graph. Only actors
// publishing private vertices need a separate mutable slot. The cache and
// its GL names have exactly the lifetime of the uploaded world.
type ActorCounts struct {
	Instances, Animated, Sprites, Remaps, Draws, Triangles, Lines int
	ResidentBytes, UploadBytes, Unresolved, Ownship               int
}
type actorKey struct {
	geometry, private string
	sprite            int
	edge              r.GraphChildOverride
}
type actorMesh struct {
	landingMat          bool
	disc, inverse       bool
	vao, vbo, ebo       uint32
	vertices            []Vertex
	indices             []uint32
	refs                []int
	children            [][2]int
	faces, lines, shade int
	first, last         int
	radius              float64
	used, seen          uint64
}
type actorDraw struct {
	m         *actorMesh
	transform [16]float32
}
type actorSet struct {
	cache   map[actorKey]*actorMesh
	draws   []actorDraw
	retired []*actorMesh
	frame   uint64
	bytes   int
}

var inactive [4]float32
var attachments = [2]uint32{0x8ce0, 0x8ce1}

func (m *actorMesh) bytes() int { return len(m.vertices)*32 + len(m.indices)*4 }
func (m *actorMesh) close(d *Device) {
	if m.vao == 0 {
		return
	}
	d.DeleteVertexArrays(1, &m.vao)
	d.DeleteBuffers(1, &m.vbo)
	d.DeleteBuffers(1, &m.ebo)
	m.vao = 0
}
func (q *actorSet) release(d *Device) {
	for _, m := range q.cache {
		m.close(d)
	}
	for _, m := range q.retired {
		m.close(d)
	}
	*q = actorSet{}
}

// Compile the seven-by-four authored sprite family lazily as runs of
// opaque indexed texels. Coordinates are logical offsets from a world
// pivot. Transparent gaps neither colour nor occlude the background.
func impactMesh(b *world.Bundle, slot int) *actorMesh {
	s := b.Combat.ImpactSprites[slot-1]
	m := new(actorMesh)
	for y := 0; y < s.Height; y++ {
		for x := 0; x < s.Width; {
			i := s.Pixels[y*s.Width+x]
			j := x + 1
			for j < s.Width && i == s.Pixels[y*s.Width+j] {
				j++
			}
			if i != 0 {
				n := uint32(len(m.vertices))
				for _, v := range [4][2]int{{x, y}, {x, y + 1}, {j, y + 1}, {j, y}} {
					m.vertices = append(m.vertices, Vertex{XYZ: [3]float32{float32(v[0] - s.Width/2), float32(s.Height/2 - v[1])}, Word: float32(i) * 257})
				}
				m.indices = append(m.indices, n, n+1, n+2, n, n+2, n+3)
			}
			x = j
		}
	}
	m.faces = len(m.indices)
	return m
}

// Paint in one BSP plane is ordered. Independently interpolated depth
// can reverse that order at adjacent samples. Share a single depth equation
// only after checking the actual integer geometry, not just its BSP label.
const sharedDepth = 1 << 20
const roundStroke = 1 << 19

func coplanar(group []Vertex) bool {
	origin := group[0].XYZ
	var a, n [3]int64
	for _, u := range group[1:] {
		v := [3]int64{int64(u.XYZ[0] - origin[0]), int64(u.XYZ[1] - origin[1]), int64(u.XYZ[2] - origin[2])}
		switch {
		case a == [3]int64{}:
			a = v
		case n == [3]int64{}:
			n = [3]int64{a[1]*v[2] - a[2]*v[1], a[2]*v[0] - a[0]*v[2], a[0]*v[1] - a[1]*v[0]}
		case n[0]*v[0]+n[1]*v[1]+n[2]*v[2] != 0:
			return false
		}
	}
	return n != [3]int64{}
}

func markLayeredPlanes(v []Vertex) {
	for len(v) > 0 {
		p := v[0].Plane
		end := 1
		for end < len(v) && v[end].Plane == p {
			end++
		}
		group := v[:end]
		v = v[end:]
		if len(group) < 5 || p == [4]float32{} {
			continue
		}
		axial := -1
		for j, x := range p[:3] {
			if x != 0 {
				if axial >= 0 {
					axial = -1
					break
				}
				axial = j
			}
		}
		mixed := false
		for _, u := range group {
			// The sloped normal and distance are rounded independently in the
			// source. Reject unrelated BSP splitters even on flat geometry.
			if u.Word <= 0 || u.Word >= 65535 ||
				axial >= 0 && u.XYZ[axial] != group[0].XYZ[axial] ||
				axial < 0 && math.Abs(float64(p[3]+p[0]*u.XYZ[0]+p[1]*u.XYZ[1]+p[2]*u.XYZ[2])) > 512 {
				mixed = false
				break
			}
			mixed = mixed || u.Word != group[0].Word
		}
		if mixed && (axial >= 0 || coplanar(group)) {
			for i := range group {
				group[i].Word += sharedDepth
			}
		}
	}
}

// Two-sided groups normally carry a zero plane so neither side is culled.
// Preserve the actual plane on painted groups only, and flag it independently
// of the visibility test. A quad or a line with no paint keeps its old data.
const bothSides = 1 << 21

func markDoubleSidedPaint(v []Vertex, p world.Plane) {
	if len(v) < 5 {
		return
	}
	for _, u := range v {
		if u.Word <= 0 || u.Word >= 65535 {
			return
		}
	}
	for i := range v {
		v[i].Plane = [4]float32{float32(p[0]), float32(p[1]), float32(p[2]), float32(p[3])}
	}
	markLayeredPlanes(v)
	for i := range v {
		if v[i].Word >= sharedDepth {
			v[i].Word += bothSides
		} else {
			v[i].Plane = [4]float32{}
		}
	}
}

func compileActor(a r.DisplayActor, in r.Instance) *actorMesh {
	g := *a.Geometry
	m := new(actorMesh)
	if in.MutableModel != nil {
		m.children = slices.Clone(g.Children)
	}
	if e := in.GraphChild; e != nil && e.Node >= 0 && e.Node < len(g.Children) && e.Side >= 0 && e.Side < 2 {
		g.Children = slices.Clone(g.Children)
		g.Children[e.Node][e.Side] = e.Child
	}
	if g.Generator != nil {
		g = *cluster(&g)
	}
	if g.EmbeddedPreparation == world.EmbeddedPlayerFlare {
		g.Vertices = []world.Vertex{{0, 32, 0}, {8, 0, 8}, {8, 0, -8}, {-8, 0, 8}, {-8, 0, -8}}
	}
	// Initial embedded vertices can be coincident until the first publication.
	if in.Explosion && len(g.Vertices) == len(a.Vertices) {
		g.Vertices = a.Vertices
	}
	compiler := Terrain{refs: []int{}}
	part := compiler.compile(&g, map[uint16]bool{})
	m.landingMat = part.landingMat
	m.vertices, m.refs = compiler.Vertices, compiler.refs
	if g.Generator != nil || g.EmbeddedPreparation == world.EmbeddedPlayerFlare {
		m.refs = nil
	}
	m.disc = compiler.Stats.Discs > 0 && compiler.Stats.Faces == compiler.Stats.Discs
	m.radius = max(part.Radius, float64(g.Extent)*4)
	var shade []uint32
	for i := 0; i < part.Count; i += 3 {
		w := m.vertices[compiler.Indices[i]].Word
		if w == 0 || w == 65535 {
			m.inverse = m.inverse || w == 65535
			shade = append(shade, compiler.Indices[i:i+3]...)
		} else {
			m.indices = append(m.indices, compiler.Indices[i:i+3]...)
		}
	}
	m.faces, m.lines, m.shade = len(m.indices), part.Lines, len(shade)
	m.indices = append(m.indices, compiler.Indices[part.Count:]...)
	m.indices = append(m.indices, shade...)
	markLayeredPlanes(m.vertices)
	m.sharePanelDepth()
	// A line owns separate vertices. Round its projected endpoints as
	// Floating does, without moving the attached fill or changing depth.
	for _, k := range m.indices[m.faces : m.faces+m.lines] {
		v := &m.vertices[k]
		if v.Word > 0 && v.Word < bothSides*2 {
			v.Word += roundStroke
		}
	}
	return m
}

// A warped source polygon may yield just one triangle that lies on a
// painted axial panel in another BSP group. Give only that triangle the
// panel's depth equation. Keep its own visibility plane and submission order.
func (m *actorMesh) sharePanelDepth() {
	var panels [3][]float32
	for _, v := range m.vertices {
		if v.Word < sharedDepth || v.Word >= bothSides {
			continue
		}
		for axis := range 3 {
			if v.Plane[axis] != 0 && v.Plane[(axis+1)%3] == 0 && v.Plane[(axis+2)%3] == 0 {
				if !slices.Contains(panels[axis], v.XYZ[axis]) {
					panels[axis] = append(panels[axis], v.XYZ[axis])
				}
				break
			}
		}
	}
	for axis, list := range panels {
		if len(list) == 0 {
			continue
		}
		for i := 0; i < m.faces; i += 3 {
			tri := m.indices[i : i+3]
			a := m.vertices[tri[0]]
			x := a.XYZ[axis]
			if a.Word <= 0 || a.Word >= 65535 || a.Plane[axis] == 0 {
				continue
			}
			if a.Plane[(axis+1)%3] == 0 && a.Plane[(axis+2)%3] == 0 {
				continue
			} // already axial
			if m.vertices[tri[1]].XYZ[axis] != x || m.vertices[tri[2]].XYZ[axis] != x || !slices.Contains(list, x) {
				continue
			}
			// Bits 16..17 are free on plain inks. Duplicate only these three
			// references so the neighbouring sloped triangle stays untouched.
			for j, k := range tri {
				v := m.vertices[k]
				v.Word += sharedDepth + float32((axis+1)<<16)
				tri[j] = uint32(len(m.vertices))
				m.vertices = append(m.vertices, v)
				if m.refs != nil {
					m.refs = append(m.refs, m.refs[k])
				}
			}
		}
	}
}

// Compiled vertices may repeat at material boundaries. Update only the
// dirty local range, retaining the authored planes even for mutable hulls.
func (m *actorMesh) syncVertices(v []world.Vertex) {
	for i, k := range m.refs {
		p := v[k]
		xyz := [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
		if m.vertices[i].XYZ == xyz {
			continue
		}
		m.vertices[i].XYZ = xyz
		if m.last == 0 || i < m.first {
			m.first = i
		}
		m.last = max(m.last, i+1)
	}
}

func (t *Terrain) Actors(batch *Batch, renderer *r.Renderer, s *r.Scene, visual *r.VisualState) {
	q := &t.actors
	if q.cache == nil {
		q.cache = make(map[actorKey]*actorMesh)
	}
	q.frame++
	q.draws = q.draws[:0]
	var stats ActorCounts
	cam := camera{lens: r.TerrainCamera(*s, t.static.objects)}
	cam.frustum()
	for _, in := range s.Instances {
		if _, ok := t.static.structures[in.ModelID]; ok && fixed(in) && !batch.portrait {
			continue
		}
		var a r.DisplayActor
		var ok bool
		if batch.portrait {
			a, ok = renderer.PanelActor(s, visual, in)
		} else {
			a, ok = renderer.DisplayActor(s, visual, in, t.static.objects)
		}
		if !ok {
			continue
		}
		key := actorKey{sprite: a.Sprite}
		if in.GraphChild != nil {
			key.edge = *in.GraphChild
		}
		if a.Geometry != nil {
			key.geometry = a.Geometry.ID
			if in.MutableModel != nil || in.Callback == 1 || in.Callback == 2 {
				key.private = in.ID
			}
		}
		m := q.cache[key]
		if m != nil && in.MutableModel != nil && !slices.Equal(m.children, a.Geometry.Children) {
			q.retired = append(q.retired, m)
			q.bytes -= m.bytes()
			m = nil
		}
		if m == nil {
			if a.Sprite > 0 {
				m = impactMesh(renderer.Assets, a.Sprite)
			} else {
				m = compileActor(a, in)
			}
			q.cache[key] = m
			q.bytes += m.bytes()
		}
		m.seen = q.frame
		v := a.Position
		radius := m.radius + 64
		if a.Billboard {
			radius *= 8
		}
		if !batch.portrait && cam.outside(v[0], v[1], v[2], radius) {
			continue
		}
		if len(m.indices) == 0 {
			stats.Unresolved++
			continue
		}
		if a.Sprite > 0 {
			stats.Sprites++
		} else if m.used != q.frame {
			m.syncVertices(a.Vertices)
		}
		if m.used != q.frame {
			if m.vao == 0 {
				stats.UploadBytes += m.bytes()
			} else {
				stats.UploadBytes += (m.last - m.first) * 32
			}
		}
		m.used = q.frame
		draw := actorDraw{m: m}
		for j := range 3 {
			draw.transform[j] = float32(v[j])
			for k := range 3 {
				draw.transform[4+j*4+k] = float32(a.Rotation[j][k])
			}
		}
		draw.transform[3] = 1
		if a.Billboard {
			draw.transform[3] = 2
		}
		if a.Sprite > 0 {
			draw.transform[3] = 3
		}
		q.draws = append(q.draws, draw)
		if in.ID != "" && in.ID == s.OwnshipID {
			stats.Ownship++
		}
		if in.Callback != 0 || in.MutableModel != nil || in.Explosion {
			stats.Animated++
		}
		stats.Instances++
		stats.Triangles += (m.faces + m.shade) / 3
		stats.Lines += m.lines / 2
		if m.faces > 0 {
			stats.Draws++
		}
		if m.lines > 0 {
			stats.Draws++
		}
		if m.shade > 0 {
			stats.Remaps++
			stats.Draws++
		}
	}
	// Avoid retaining retired mission/effect IDs across long flights.
	for k, m := range q.cache {
		if k.private != "" && q.frame-m.seen > 90 {
			q.retired = append(q.retired, m)
			q.bytes -= m.bytes()
			delete(q.cache, k)
		}
	}
	stats.ResidentBytes = q.bytes
	batch.Dynamic = stats
}

func (m *actorMesh) bind(d *Device) {
	if m.vao == 0 {
		d.GenVertexArrays(1, &m.vao)
		d.BindVertexArray(m.vao)
		d.GenBuffers(1, &m.vbo)
		d.GenBuffers(1, &m.ebo)
		d.BindBuffer(array, m.vbo)
		d.BufferData(array, uintptr(len(m.vertices)*32), unsafe.Pointer(&m.vertices[0]), 0x88e8)
		d.BindBuffer(0x8893, m.ebo)
		d.BufferData(0x8893, uintptr(len(m.indices)*4), unsafe.Pointer(&m.indices[0]), 0x88e4)
		for i := range uint32(2) {
			d.EnableVertexAttribArray(i)
			d.VertexAttribPointer(i, 4, 0x1406, 0, 32, uintptr(i)*16)
		}
	} else {
		d.BindVertexArray(m.vao)
		if m.last > 0 {
			d.BindBuffer(array, m.vbo)
			d.BufferSubData(array, uintptr(32*m.first), uintptr(32*(m.last-m.first)), unsafe.Pointer(&m.vertices[m.first]))
		}
	}
	m.first, m.last = 0, 0
}

func (t *Target) drawActors(a Batch, mode int32, program worldProgram) {
	d := t.d
	q := &d.world.actors
	for _, m := range q.retired {
		m.close(d)
	}
	clear(q.retired)
	q.retired = q.retired[:0]
	for i := range q.draws {
		p := &q.draws[i]
		m := p.m
		m.bind(d)
		// The history callback publishes its opaque stipple samples in
		// source order. Test against the solid world without making one
		// large disc suppress subsequent smaller rings.
		if m.disc {
			d.DepthMask(0)
		}
		d.Uniform4fv(program.actor, 4, &p.transform[0])
		if m.faces > 0 {
			blend := m.landingMat && mode == 0 && a.detail[4] == 2
			if blend {
				d.matBlend(true)
			}
			purego.SyscallN(d.drawIndexed, 4, uintptr(m.faces), 0x1405, 0, 1)
			if blend {
				d.matBlend(false)
			}
		}
		if m.lines > 0 {
			purego.SyscallN(d.drawIndexed, 1, uintptr(m.lines), 0x1405, uintptr(4*m.faces), 1)
		}
		if m.disc {
			d.DepthMask(1)
		}
	}
	if mode != 0 || a.Dynamic.Remaps == 0 {
		return
	}
	// For the ordinary 0000 family we can accumulate hit counts in the
	// spare high nibble of the band channel. No attachment is sampled.
	// Keep depth tests against solid geometry, not prior transparent hits.
	// The two distance remaps are not commutative. Mixed operations and
	// standalone diagnostics retain the detached lookup below.
	t.counted = t.output != 0 || a.panel
	for i := range q.draws {
		if q.draws[i].m.inverse {
			t.counted = false
			break
		}
	}
	if t.counted {
		d.Uniform1i(program.diagnostic, 5)
		d.DepthMask(0)
		d.Enable(0xbe2)
		d.BlendFunc(1, 1)
		t.drawShades(program)
		d.BlendFunc(0x302, 0x303)
		d.Disable(0xbe2)
		d.DepthMask(1)
		return
	}
	// Switch from writing RG8 to sampling it only after detaching it.
	d.DrawBuffers(1, &attachments[0])
	d.FramebufferTexture2D(fb, 0x8ce1, tex, 0, 0)
	d.ActiveTexture(0x84c2)
	d.BindTexture(tex, t.indices)
	d.Uniform1i(program.diagnostic, 4)
	t.drawShades(program)
	d.BindTexture(tex, 0)
	d.ActiveTexture(0x84c0)
}

func (t *Target) drawShades(program worldProgram) {
	d := t.d
	q := &d.world.actors
	for i := range q.draws {
		p := &q.draws[i]
		m := p.m
		if m.shade == 0 {
			continue
		}
		d.BindVertexArray(m.vao)
		d.Uniform4fv(program.actor, 4, &p.transform[0])
		purego.SyscallN(d.drawIndexed, 4, uintptr(m.shade), 0x1405, uintptr(4*(m.faces+m.lines)), 1)
	}
}
