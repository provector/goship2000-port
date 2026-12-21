package render3d

import (
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/rasterlayout"
	"image/color"
	"math"
)

// Visibility belongs to the displayed sortie, never the canonical scene.
type Visibility uint8

const (
	UnknownVisibility Visibility = iota
	Excellent
	Good
	Limited
	Poor
)

func (v Visibility) Attenuates() bool { return v >= Excellent && v <= Poor }

type atmosphereRequest struct {
	profile atmosphere.Profile
	palette color.Palette
}

const bandCount = 16

// Fixed physical slant range of the original 19x19 experiment. Changing
// the number of submitted rings must never change a surface's colour.
const atmosphereRange = 9 * 8192

type skyTable struct {
	valid    bool
	curve    string
	strength float64
	rgb      [256][3]byte
	ink      [bandCount][256]byte
}

// One slot per animation phase. Full palette keys also handle changes
// of theatre, selected DAC bank and temporary weather effects.
type atmosphereBuffer struct {
	tables                  [6]skyTable
	next                    int
	band                    []byte
	left, right             [rasterlayout.MaxHeight]int
	layout                  *rasterlayout.Layout
	cx, cy                  int
	sx, sy, start, maxScale float64
	near                    bool
	full                    float64
	curve                   string
	plane                   depthPlane
}

func (h *atmosphereBuffer) lookup(pal color.Palette, strength float64) *skyTable {
	var p [256][3]byte
	for i, c := range pal {
		r, g, b, _ := c.RGBA()
		p[i] = [3]byte{byte(r >> 8), byte(g >> 8), byte(b >> 8)}
	}
	for i := range h.tables {
		t := &h.tables[i]
		if t.valid && t.curve == h.curve && t.strength == strength && t.rgb == p {
			return t
		}
	}
	t := &h.tables[h.next]
	h.next = (h.next + 1) % len(h.tables)
	t.valid = true
	t.curve = h.curve
	t.strength = strength
	t.rgb = p
	horizon := p[0xae]
	for k := range t.ink {
		u := float64(k) / (bandCount - 1)
		a := strength / 100 * u * u * (3 - 2*u)
		if h.curve == "Linear" || h.curve == "Dense" {
			a = strength / 100 * (atmosphere.Profile{Curve: h.curve}).Weight(u)
		}
		for i, c := range p {
			best, dist := i, 1<<29
			var q [3]int
			for j := range q {
				q[j] = int(math.Round((1-a)*float64(c[j]) + a*float64(horizon[j])))
			}
			for j, v := range p {
				// Do not turn a stationary surface into a palette-cycle effect.
				if j >= 154 && j < 160 && i != j {
					continue
				}
				r, g, b := q[0]-int(v[0]), q[1]-int(v[1]), q[2]-int(v[2])
				s := 2*r*r + 3*g*g + b*b
				if s < dist || s == dist && j == i {
					dist = s
					best = j
				}
			}
			t.ink[k][i] = byte(best)
		}
	}
	return t
}

func (h *atmosphereBuffer) begin(f *frame, start int) {
	h.full = atmosphereRange
	h.curve = ""
	h.start = float64(start) / 100
	if len(h.band) != len(f.dst) {
		h.band = make([]byte, len(f.dst))
	} else {
		clear(h.band)
	}
	h.layout = f.scene.Layout()
	h.cx = f.view.Center.X
	h.cy = f.view.Center.Y
	h.sx = math.Ldexp(2*Width/(256*float64(h.layout.Width)), -int(f.view.DepthScale))
	h.sy = math.Ldexp(2*Height/(256*float64(h.layout.PictureHeight)), -int(f.view.DepthScale))
	// Conservative slant/forward ratio for any screen sample. Include
	// off-centre apertures rather than assuming a particular field of view.
	dx := max(math.Abs(float64(h.cx)), math.Abs(float64(h.layout.Width-h.cx))) * h.sx
	dy := max(math.Abs(float64(h.cy)), math.Abs(float64(h.layout.Height-h.cy))) * h.sy
	h.maxScale = 4 * math.Sqrt(1+dx*dx+dy*dy)
	for i := range h.left {
		h.left[i] = h.layout.Width
		h.right[i] = -1
	}
	h.near = true
}
func (h *atmosphereBuffer) sample(x, y int) byte {
	dx, dy := float64(x-h.cx)*h.sx, float64(y-h.cy)*h.sy
	r := 4 * math.Sqrt(1+dx*dx+dy*dy) / float64(h.plane.at(x, y))
	return byte(math.Round((bandCount - 1) * min(1., max(0., (r/h.full-h.start)/(1-h.start)))))
}

func (f *frame) setDepth(p depthPlane) {
	if f.deck != nil {
		f.deck.plane = p
	}
	if h := f.haze; h != nil {
		h.plane = p
		h.near = p.low*h.full*h.start > h.maxScale
	}
}

// Last writer only. A remap shades the previous surface and inherits
// its distance. Transparent cells preserve their original band too.
func (h *atmosphereBuffer) span(y, l, r int, word uint16) {
	if word == 0 || word == 0xffff || r < l {
		return
	}
	near := h.near
	if !near {
		p := h.plane
		lo := p.base + p.y*float64(y) + min(p.x*float64(l), p.x*float64(r))
		near = min(lo, p.high)*h.full*h.start > h.maxScale
	}
	if near && (l > h.right[y] || r < h.left[y]) {
		return
	}
	i := y * h.layout.Width
	if near && byte(word) != 0 {
		clear(h.band[i+l : i+r+1])
		return
	}
	h.left[y] = min(h.left[y], l)
	h.right[y] = max(h.right[y], r)
	door := sourceScreenDoorSpan(h.layout.LogicalY[y], h.layout.LogicalX[l], h.layout.LogicalX[r], 1)
	for a := l; a <= r; {
		b := min(r, a|15)
		var v byte
		if !near {
			v = h.sample((a+b)/2, y)
		}
		if byte(word) == 0 {
			for x := a; x <= b; x++ {
				if door.writes(h.layout.LogicalX[x]) {
					h.band[i+x] = v
				}
			}
		} else {
			for x := i + a; x <= i+b; x++ {
				h.band[x] = v
			}
		}
		a = b + 1
	}
}

func (h *atmosphereBuffer) resolve(dst, mask []byte, pal color.Palette, strength float64) {
	table := h.lookup(pal, strength)
	for y, r := range h.right {
		if r < 0 {
			continue
		}
		row := y * h.layout.Width
		for i := row + h.left[y]; i <= row+r; i++ {
			k := h.band[i]
			if k == 0 {
				continue
			}
			v := table.ink[k][dst[i]]
			if v != dst[i] {
				dst[i] = v
				if mask != nil {
					mask[i] = 0
				}
			}
		}
	}
}
