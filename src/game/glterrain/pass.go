//go:build !headless || gl1

package glterrain

import (
	"github.com/ebitengine/purego"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"math"
	"unsafe"
)

// Instance IDs encode exact, centred cell origins. Subtract the integral
// camera before the small fractional part. One-sided groups use the same
// biased plane as the software BSP, independently of triangle winding.
type Counts struct{ Objects, Structures, Eligible, Submitted, Draws, Triangles, Segments, Indices, UploadBytes int }
type Batch struct {
	detail          [20]float32 // ground, selectors, water, drift and sunlight
	HideRain        bool
	Particles       int32
	Simplified      bool
	Dynamic         ActorCounts
	panel, portrait bool
	values          [14 * 4]float32
	rect            [4]int32
	Counts
}

// Pattern uses the published visual tick, including for repeated or paused views.
func (a *Batch) Pattern(mode int, phase uint64) {
	a.Wind(mode, phase, 0, 0)
}

// Wind Cycle uses published 12 Hz ticks and mission speed. Its six
// staggered patterns are independent of the direction of travel.
func (a *Batch) Wind(mode int, phase uint64, speed int, _ uint16) {
	a.values[38], a.values[39] = 0, -1
	if mode != 1 {
		return
	}
	a.values[38] = 1
	if speed > 0 {
		ticks := max(2, 12-speed/3)
		a.values[39] = float32(phase%uint64(ticks*6)) / float32(ticks)
	}
}

type camera struct {
	lens   r.TerrainLens
	eye    [3]float64
	planes [6][4]float64
}

// A conservative sphere/plane test rejects cells, never projects a polygon.
// Corners and plane crossings remain subject to hardware clipping.
func (c *camera) frustum() {
	v := c.lens
	b := v.Bounds
	for i := range 4 {
		k := i / 2
		sign := 1. - 2*float64(i%2)
		a := [4]int{v.Center.X - b.Left + 1, b.Right - v.Center.X + 1, b.Bottom - v.Center.Y + 1, v.Center.Y - b.Top + 1}
		var l float64
		for j := range 3 {
			q := sign*v.Focal[k]*v.Rotation[j][k] + float64(a[i])*v.Rotation[j][2]
			c.planes[i][j] = q
			l += q * q
		}
		for j := range 3 {
			c.planes[i][j] /= math.Sqrt(l)
		}
	}
	for j := range 3 {
		c.planes[4][j] = v.Rotation[j][2]
		c.planes[5][j] = -v.Rotation[j][2]
	}
	c.planes[4][3] = -v.Near
	c.planes[5][3] = v.Far
}
func (c *camera) reject(i int, radius float64) bool {
	x, y, z := float64((i%64)*8192+4096)-c.eye[0], -c.eye[1], float64((63-i/64)*8192+4096)-c.eye[2]
	return c.outside(x, y, z, radius)
}
func (c *camera) outside(x, y, z, radius float64) bool {
	for _, p := range c.planes {
		if p[0]*x+p[1]*y+p[2]*z+p[3] < -radius-1 {
			return true
		}
	}
	return false
}

// Prepare and Draw are serialized on a single owner. Only visible 16-byte
// instance numbers change. Group capacities are retained across frames.
func (t *Terrain) Prepare(s r.Scene, level, width, height int) Batch {
	v := r.TerrainCamera(s, level)
	l := s.Layout()
	ph, top := l.PictureHeight, l.Top
	if l.Width != width || l.Height != height {
		// Diagnostic widescreen targets use a centred 4:3 gate.
		scale := float64(height) / float64(ph)
		ph = height
		top = 0
		v.Center.X = width / 2
		v.Center.Y = int(.35 * float64(height))
		v.Focal[0] *= scale
		v.Focal[1] *= scale
		v.Bounds = r.Rect{Left: 0, Top: 0, Right: width - 1, Bottom: height - 1}
	}
	a := Batch{}
	if len(s.World) >= 4 && s.World[:4] == "PHIL" {
		a.values[11] = 1
	}
	if len(s.World) >= 4 && s.World[:4] == "EURO" {
		a.values[11] = 2
	}
	axis := r.SkyAxis(s, t.sine)
	copy(a.values[32:], axis[:])
	a.values[15] = float32(s.GraphicsOptions & 1)
	b := v.Bounds
	a.rect = [4]int32{int32(b.Left), int32(height - 1 - b.Bottom), int32(b.Right - b.Left + 1), int32(b.Bottom - b.Top + 1)}
	eye := [3]float64{float64(s.Camera.H0), float64(int16(s.Camera.Height)), float64(s.Camera.H1)}
	for j := range 3 {
		a.values[j] = float32(eye[j])
		a.values[4+j] = float32(s.CameraFraction.Position[j])
		eye[j] += s.CameraFraction.Position[j]
		for k := range 3 {
			a.values[8+k*4+j] = float32(v.Rotation[j][k])
		}
	}
	w, h := float64(width), float64(height)
	a.values[3], a.values[7] = float32(2/w), float32(2/h)
	n, f := v.Near, v.Far
	for i, x := range [...]float64{2 * v.Focal[0] / w, 2 * v.Focal[1] / h, 2*(float64(v.Center.X)+.5)/w - 1, 1 - 2*(float64(v.Center.Y)+.5)/h, (f + n) / (f - n), -2 * f * n / (f - n), f, 0, 320 / w, h, float64(top), 200 / float64(ph)} {
		a.values[20+i] = float32(x)
	}
	c := camera{lens: v, eye: eye}
	c.frustum()
	for j := range t.parts {
		t.parts[j].Cells = t.parts[j].Cells[:0]
	}
	visit := func(i, k int) {
		a.Eligible++
		m := &t.parts[k]
		if c.reject(i, m.Radius) {
			return
		}
		m.Cells = append(m.Cells, placement{3: float32(i)})
		a.Submitted++
	}
	if level == 9 {
		for i, k := range t.grid {
			visit(i, k)
		}
	} else {
		x, z := int(s.Camera.H0)/8192, int(s.Camera.H1)/8192
		r.TerrainOffsets(level, s.Camera.Height, func(dx, dz int) {
			u, v := x+dx, z+dz
			if u < 0 || u >= 64 || v < 0 || v >= 64 {
				return
			}
			i := (63-v)*64 + u
			visit(i, t.grid[i])
		})
	}
	for k, i := range t.witness {
		visit(i, len(t.parts)-len(t.witness)+k)
	}
	if t.static != nil {
		t.collect(s, level, &c, &a)
	}
	t.visible = t.visible[:0]
	for _, m := range t.parts {
		if count := len(m.Cells); count != 0 {
			t.visible = append(t.visible, m.Cells...)
			a.Triangles += count * m.Count / 3
			a.Segments += count * m.Lines / 2
			if m.Count > 0 {
				a.Draws++
			}
			if m.Lines > 0 {
				a.Draws++
			}
		}
	}
	a.UploadBytes = 16 * len(t.visible)
	a.Indices = 3*a.Triangles + 2*a.Segments
	return a
}

// With the FBO bound the pass owns its VAO, program, texture unit 0,
// depth, scissor and blend state. The viewer owns its context exclusively.
func (t *Target) Draw(a Batch, mode int32) {
	d := t.d
	w := d.world
	t.ready = false
	t.counted = false
	d.BindFramebuffer(fb, t.id)
	d.Viewport(0, 0, t.W, t.H)
	d.Disable(0xb44)
	d.Disable(0xbe2)
	d.Disable(0xbd0)
	d.Disable(0xc11)
	d.Enable(0xb71)
	d.DepthFunc(0x203)
	q := d.colors[0xa6*4:]
	d.ClearColor(float32(q[0])/255, float32(q[1])/255, float32(q[2])/255, 1)
	if mode == 3 {
		d.ClearColor(0, 0, 0, 1)
	}
	if a.portrait {
		d.ClearColor(0, 0, 0, 0)
	}
	if mode == 0 {
		d.FramebufferTexture2D(fb, 0x8ce1, tex, t.indices, 0)
		d.DrawBuffers(2, &attachments[0])
	}
	d.Clear(0x4100)
	d.Enable(0xc11)
	if a.panel {
		d.Viewport(-a.rect[0], -a.rect[1], int32(2/a.values[3]+.5), int32(2/a.values[7]+.5))
		d.Scissor(0, 0, t.W, t.H)
		a.values[36], a.values[37] = float32(a.rect[0]), float32(a.rect[1])
	} else {
		d.Scissor(a.rect[0], a.rect[1], a.rect[2], a.rect[3])
	}
	detail := a.detail
	if a.panel || a.portrait || mode != 0 {
		detail = [20]float32{}
	}
	program := d.full
	if d.plain.id != 0 && detail == [20]float32{} {
		program = d.plain
	}
	d.UseProgram(program.id)
	grain := detail[3] > 0
	wave := detail[6] != 0 || grain && detail[5] > 0
	if grain {
		d.bindMask(0x84c4, &d.grain, groundMasks)
	}
	if wave {
		d.bindMask(0x84c5, &d.wave, surfaceMasks)
	}
	d.Uniform4fv(program.groundLocation, 5, &detail[0])
	a.values[27] = d.onset
	copy(a.values[40:44], d.fog.rangeInfo[:])
	copy(a.values[52:], d.fog.blend[:])
	if a.panel {
		a.values[27] = -1
		clear(a.values[52:])
	} else if t.output != 0 && mode == 0 {
		// Only the composed main world may use alpha for transmittance.
		// Secondary images still use it for aperture coverage.
		a.values[55] = 1
	}
	if d.patterns != 0 {
		a.values[19] = 1
		if a.Simplified {
			a.values[19] = 2
		}
		d.ActiveTexture(0x84c1)
		d.BindTexture(tex, d.patterns)
		d.ActiveTexture(0x84c3)
		d.BindTexture(tex, d.contours)
		d.ActiveTexture(0x84c0)
	}
	d.Uniform4fv(program.actor, 1, &inactive[0])
	d.Uniform4fv(program.uniforms, int32(len(a.values)/4), &a.values[0])
	d.Uniform1i(program.diagnostic, mode)
	d.BindTexture(tex, d.palette)
	d.BindVertexArray(d.vao)
	if mode == 0 && !a.portrait {
		d.Disable(0xb71)
		d.Uniform1i(program.diagnostic, -1)
		d.DrawArraysInstanced(4, 0, 3, 1)
		d.Uniform1i(program.diagnostic, mode)
		d.Enable(0xb71)
	}
	d.BindBuffer(array, d.instances)
	if len(w.visible) != 0 {
		d.BufferSubData(array, 0, uintptr(a.UploadBytes), unsafe.Pointer(&w.visible[0]))
	}
	var off uintptr
	for _, m := range w.parts {
		n := int32(len(m.Cells))
		if n == 0 {
			continue
		}
		purego.SyscallN(d.instancePointer, 2, 4, 0x1406, 0, 16, off)
		off += uintptr(n) * 16
		if m.Count > 0 {
			blend := m.landingMat && mode == 0 && a.detail[4] == 2
			if blend {
				d.matBlend(true)
			}
			purego.SyscallN(d.drawIndexed, 4, uintptr(m.Count), 0x1405, uintptr(4*m.First), uintptr(n))
			if blend {
				d.matBlend(false)
			}
		}
		if m.Lines > 0 {
			purego.SyscallN(d.drawIndexed, 1, uintptr(m.Lines), 0x1405, uintptr(4*(m.First+m.Count)), uintptr(n))
		}
	}
	if a.Dynamic.Instances > 0 || len(w.actors.retired) > 0 {
		t.drawActors(a, mode, program)
	}
	if mode == 0 && !a.panel && a.Particles > 0 {
		// The empty VAO avoids indexing the last actor or instance buffer.
		d.BindVertexArray(d.weatherVAO)
		d.Uniform1i(program.diagnostic, 6)
		d.DrawArraysInstanced(4, 0, 6, a.Particles)
	}
	d.BindVertexArray(0)
	d.BindBuffer(array, 0)
	d.BindTexture(tex, 0)
	if d.patterns != 0 {
		d.ActiveTexture(0x84c3)
		d.BindTexture(tex, 0)
		d.ActiveTexture(0x84c1)
		d.BindTexture(tex, 0)
		d.ActiveTexture(0x84c0)
	}
	if wave {
		d.ActiveTexture(0x84c5)
		d.BindTexture(tex, 0)
		d.ActiveTexture(0x84c0)
	}
	if grain {
		d.ActiveTexture(0x84c4)
		d.BindTexture(tex, 0)
		d.ActiveTexture(0x84c0)
	}
	d.UseProgram(0)
	d.Disable(0xc11)
	d.Disable(0xb71)
	d.Enable(0xbe2)
	d.Enable(0xbd0)
	d.BindFramebuffer(fb, 0)
}

// AddPadWitness is restricted to the two non-oriented, static assets of
// the private W62 seed 41 diagnostic. It is not a general model renderer.
func (t *Terrain) AddPadWitness(b *world.Bundle, items []r.Instance) {
	for _, item := range items {
		if item.Oriented || item.Callback != 0 || (item.ModelID != 131 && item.ModelID != 88) {
			panic("unexpected witness")
		}
		g := b.Geometries[b.Models[item.ModelID]]
		start := len(t.Vertices)
		m := t.compile(g, map[uint16]bool{})
		offset := [3]float32{float32(item.H0%8192) - 4096, float32(item.Height), float32(item.H1%8192) - 4096}
		for i := start; i < len(t.Vertices); i++ {
			v := &t.Vertices[i]
			for j := range 3 {
				v.XYZ[j] += offset[j]
				v.Plane[3] -= offset[j] * v.Plane[j]
			}
		}
		m.Radius += 8192
		t.parts = append(t.parts, m)
		t.witness = append(t.witness, r.CellIndex(item.H0, item.H1))
	}
	t.Stats.VBO = len(t.Vertices) * 32
	t.Stats.EBO = len(t.Indices) * 4
	t.Stats.InstanceBytes += 16 * len(items)
}

// Keep the terrain's atmospheric transmission in alpha. The index
// output supplies unit source alpha so palette indices never mix.
func (d *Device) matBlend(enabled bool) {
	if enabled {
		d.Enable(0xbe2)
		d.BlendFuncSeparate(0x302, 0x303, 0, 1)
	} else {
		d.Disable(0xbe2)
		d.BlendFunc(0x302, 0x303)
	}
}
