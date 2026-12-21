package render3d

import (
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/rasterlayout"
)

// Only a carrier with attached deck aircraft needs a depth comparison. The
// ship and its occupants keep their painter order. At a covered sample the
// sign distinguishes the last opaque aircraft (+) or superstructure (-).
// The hull and deck retain their established insertion and contact ordering.
type carrierDepth struct {
	inverse    []float32
	hull       []world.Vertex
	deckHeight int16
	upper      bool
	width      int
	ship       bool
	plane      depthPlane
	saved      []carrierPixel
	projected  []floatVertex
}

type carrierPixel struct {
	i                       int
	inverse                 float32
	ink, owner, style, band byte
}

// Reciprocal camera depth is affine across a projected planar primitive.
type depthPlane struct{ x, y, base, low, high float64 }

func constantDepth(z float64) depthPlane {
	inverse := 1 / z
	return depthPlane{base: inverse, low: inverse, high: inverse}
}

func (p depthPlane) at(x, y int) float32 {
	// An integer edge sample can lie just outside a nearly edge-on face.
	// Its interpolated depth must still lie within the primitive.
	return float32(min(p.high, max(p.low, p.base+p.x*float64(x)+p.y*float64(y))))
}

func projectedDepth(vertices []floatVertex) depthPlane {
	a := vertices[0]
	p := constantDepth(a[2])
	if len(vertices) < 2 {
		return p
	}
	// Clipping can leave repeated vertices. Choose a long baseline and the
	// largest triangle on the face for a stable depth plane.
	b := a
	length := 0.0
	for _, v := range vertices[1:] {
		z := 1 / v[2]
		p.low, p.high = min(p.low, z), max(p.high, z)
		dx, dy := v[0]-a[0], v[1]-a[1]
		if l := dx*dx + dy*dy; l > length {
			length, b = l, v
		}
	}
	dx, dy, dz := b[0]-a[0], b[1]-a[1], 1/b[2]-p.base
	// A line has a one-dimensional depth gradient.
	if length > 0 {
		p.x, p.y = dz*dx/length, dz*dy/length
	}
	area := 0.000001
	for _, c := range vertices[1:] {
		u, v := c[0]-a[0], c[1]-a[1]
		det := dx*v - dy*u
		if det >= -area && det <= area {
			continue
		}
		area = max(det, -det)
		w := 1/c[2] - 1/a[2]
		p.x, p.y = (dz*v-dy*w)/det, (dx*w-dz*u)/det
	}
	p.base -= a[0]*p.x + a[1]*p.y
	return p
}

func (d *carrierDepth) recordSpan(y, l, r int, word uint16, layout *rasterlayout.Layout) {
	if word == 0 || word == 0xffff {
		return
	} // destination shading
	door := sourceScreenDoorSpan(layout.LogicalY[y], layout.LogicalX[l], layout.LogicalX[r], 1)
	for x := l; x <= r; x++ {
		if byte(word) == 0 && !door.writes(layout.LogicalX[x]) {
			continue
		}
		d.recordPixel(x, y)
	}
}

func (d *carrierDepth) recordPixel(x, y int) {
	i := y*d.width + x
	v := d.plane.at(x, y)
	if d.ship {
		v = -v
		if !d.upper {
			v = 0
		}
	}
	d.inverse[i] = v
}

// Protect covered samples across all three output planes while retaining the
// original span writer's edge rules, screen-door phase and destination reads.
func (f *frame) protectCarrierPixels(bounds Rect) {
	d := f.deck
	d.saved = d.saved[:0]
	for y := max(bounds.Top, f.view.Bounds.Top); y <= min(bounds.Bottom, f.view.Bounds.Bottom); y++ {
		for x := max(bounds.Left, f.view.Bounds.Left); x <= min(bounds.Right, f.view.Bounds.Right); x++ {
			i := y*d.width + x
			other := d.inverse[i]
			if !d.ship {
				other = -other
			}
			if other <= 0 || other <= d.plane.at(x, y) {
				continue
			}
			q := carrierPixel{i: i, ink: f.dst[i], inverse: d.inverse[i]}
			if f.haze != nil {
				q.band = f.haze.band[i]
			}
			if f.scene.SkyMask != nil {
				q.owner = f.scene.SkyMask[i]
			}
			if f.styleMask != nil {
				q.style = f.styleMask[i]
			}
			d.saved = append(d.saved, q)
		}
	}
}
func (f *frame) restoreCarrierPixels() {
	for _, q := range f.deck.saved {
		f.dst[q.i] = q.ink
		if f.haze != nil {
			f.haze.band[q.i] = q.band
		}
		f.deck.inverse[q.i] = q.inverse
		if f.scene.SkyMask != nil {
			f.scene.SkyMask[q.i] = q.owner
		}
		if f.styleMask != nil {
			f.styleMask[q.i] = q.style
		}
	}
}
