//go:build !headless || gl1

package glterrain

import (
	"fmt"
	r "gunship2000-assets/game/render3d"
	"math"
	"unsafe"
)

// Capture hardware clip coordinates in a private, untimed validation pass.
// Neither normal rendering nor any CPU reference owner consumes these values.
type Projection struct {
	Samples               int
	MaxPixels, MeanPixels float64
}

func (d *Device) Projected(a Batch, s r.Scene) (Projection, error) {
	var out Projection
	p, err := d.link(vertexShader, fragmentShader, true)
	if err != nil {
		return out, err
	}
	defer d.DeleteProgram(p)
	d.UseProgram(p)
	defer d.UseProgram(0)
	d.Uniform4fv(d.GetUniformLocation(p, "frame[0]"), 9, &a.values[0])
	d.BindVertexArray(d.vao)
	defer d.BindVertexArray(0)
	d.BindBuffer(array, d.instances)
	defer d.BindBuffer(array, 0)
	var buffer uint32
	d.GenBuffers(1, &buffer)
	defer d.DeleteBuffers(1, &buffer)
	const target = 0x8c8e
	d.BindBufferBase(target, 0, buffer)
	defer d.BindBufferBase(target, 0, 0)
	total := 0
	for _, m := range d.world.parts {
		total += len(m.Cells) * m.Size
	}
	if total == 0 {
		return out, nil
	}
	d.BufferData(target, uintptr(total*16), nil, 0x88e1)
	d.Enable(0x8c89)
	d.BeginTransformFeedback(0)
	offset := 0
	for _, m := range d.world.parts {
		if len(m.Cells) > 0 {
			d.VertexAttribPointer(2, 4, 0x1406, 0, 16, uintptr(16*offset))
			d.DrawArraysInstanced(0, int32(m.Start), int32(m.Size), int32(len(m.Cells)))
			offset += len(m.Cells)
		}
	}
	d.EndTransformFeedback()
	d.Disable(0x8c89)
	if e := d.Check(); e != nil {
		return out, e
	}
	ptr := d.MapBufferRange(target, 0, uintptr(total*16), 1)
	if ptr == nil {
		return out, fmt.Errorf("feedback mapping failed")
	}
	q := unsafe.Slice((*[4]float32)(ptr), total)
	w, h := s.Dimensions()
	for _, m := range d.world.parts {
		for _, id := range m.Cells {
			i := int(id[3])
			if id[0] != 0 || id[1] != 0 || id[2] != 0 {
				q = q[m.Size:]
				continue
			}
			for _, v := range d.world.Vertices[m.Start : m.Start+m.Size] {
				c := q[0]
				q = q[1:]
				if c[3] <= 0 || math.Abs(float64(c[2])) > float64(c[3]) {
					continue
				}
				x, y, z := float64(v.XYZ[0])+float64((i%64)*8192+4096)-float64(s.Camera.H0), float64(v.XYZ[1])-float64(int16(s.Camera.Height)), float64(v.XYZ[2])+float64((63-i/64)*8192+4096)-float64(s.Camera.H1)
				cam := s.CameraFraction.Position
				px := r.TerrainPixel(s, x-cam[0], y-cam[1], z-cam[2])
				if px[0] < 0 || px[1] < 0 || px[0] >= float64(w) || px[1] >= float64(h) || px[2] < math.Ldexp(8, int(s.View.DepthScale)) {
					continue
				}
				gx := (float64(c[0])/float64(c[3])+1)*float64(w)/2 - .5
				gy := (1-float64(c[1])/float64(c[3]))*float64(h)/2 - .5
				delta := math.Hypot(gx-px[0], gy-px[1])
				out.MaxPixels = max(out.MaxPixels, delta)
				out.MeanPixels += delta
				out.Samples++
			}
		}
	}
	if d.UnmapBuffer(target) == 0 {
		return out, fmt.Errorf("feedback invalid")
	}
	out.MeanPixels /= float64(max(1, out.Samples))
	return out, d.Check()
}
