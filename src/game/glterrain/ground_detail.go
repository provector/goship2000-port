//go:build !headless || gl1

package glterrain

import (
	_ "embed"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/world"
	"math"
	"strings"
	"unsafe"
)

// These are unused static mesh roles. Their order matches the four
// independent, linear channels of the W8.4 reference (including alpha).
const (
	grass = 8 + iota
	sand
	snow
	gravel
	paving
	grassHill
	sandHill
	snowHill
)

// Paired opaque cell inks only. The same role bits on single-index
// memory spans (high byte zero) still select the original field patterns.
const (
	grassRock = 1
	sandRock  = 2
)

// Relief uses mixed ramps as well as the ordinary land inks. Keep the
// relative shade steps: the paved approaches share several individual
// colours, but have different pairings. Gulf contours reverse ink order.
func rockPair(hi, lo byte) bool {
	a, b := min(hi, lo), max(hi, lo)
	switch {
	case a >= 0xf0 && a <= 0xf4 && b <= 0xf6:
		return b-a == 1 || b-a == 2
	case a >= 0xd0 && a <= 0xd3 && b == a+1:
		return true
	case b >= 0xf0 && b <= 0xf4:
		return b-a == 0x3a || b-a == 0x6a || b-a == 0x20 || b-a == 0x1e
	}
	// Transition facets joining the land and stone ramps.
	return a == 0x72 && b == 0xb2 || (a == 0x84 || a == 0x85) && b == 0xd0 || a == 0x86 && b == 0xd3 || a == 0x88 && b == 0xd8
}

//go:embed ground-detail.rgba8
var groundMasks []byte

//go:embed surface-detail.rgba8
var surfaceMasks []byte

// The two ink bytes describe physical-pixel coverage, never an RGB key.
// Only ordinary land contours in cells may acquire a new role. In particular
// elevated bridge and roof ramps and registered memory spans are not land.
func groundRole(g *world.Geometry, p *world.Primitive) int {
	if p.Opcode < 3 || p.Opcode >= 128 || !strings.HasPrefix(g.ID, "world/") || !strings.Contains(g.ID, "/cell/") {
		return 0
	}
	hi, lo := byte(p.Colour>>8), byte(p.Colour)
	if hi == 0 || lo == 0 || waterFill(int(p.Colour)) {
		return 0
	}
	elevated := false
	for _, i := range p.Indices {
		if g.Vertices[i][1] != 0 {
			elevated = true
			break
		}
	}
	if elevated && hi != lo && rockPair(hi, lo) {
		switch {
		case strings.HasPrefix(g.ID, "world/EURO"):
			return grassRock
		case strings.HasPrefix(g.ID, "world/GULF"):
			return sandRock
		}
	}
	// Only level cell contours. These words recur on bridge sides
	// and models. Neither the central paint strokes nor the transparent
	// pads belong to these two-ink surfaces.
	if !elevated && hi != lo {
		switch {
		case strings.HasPrefix(g.ID, "world/EURO"):
			switch p.Colour {
			// Single broad infields bounded by the neighbouring grass
			// contours at road junctions, not the narrow paved strips.
			case 0x278c, 0x6585, 0x8b2a:
				return grass
			case 0xe0eb, 0xebe0, 0xe0ef, 0xefe0, 0xcfef, 0xefcf:
				return paving
			}
		case strings.HasPrefix(g.ID, "world/GULF"):
			switch p.Colour {
			case 0x7274:
				return sand
			// Pale dry flats and the infill between taxiways.
			case 0xbcf9, 0xd87b:
				return gravel
			case 0xf287, 0x87f2, 0xf2b7, 0xb7f2, 0x89f4, 0xf489, 0xb9f4:
				return paving
			}
		case strings.HasPrefix(g.ID, "world/PHIL") && p.Colour == 0xefd2, strings.HasPrefix(g.ID, "world/ANTC") && p.Colour == 0x6061:
			return paving
		}
	}
	natural := func(v byte) bool { return v >= 0x73 && v <= 0x8f || v >= 0xb1 && v <= 0xbe }
	land := natural(hi) && natural(lo)
	switch {
	case strings.HasPrefix(g.ID, "world/EURO"):
		if elevated {
			if land {
				return grassHill
			}
			return 0
		}
		if hi == lo && (hi == 0xef || hi == 0xf0) {
			return paving
		}
		if hi == 0xb4 && hi == lo {
			return gravel
		}
		if land {
			return grass
		}
	case strings.HasPrefix(g.ID, "world/PHIL"):
		if elevated {
			if land || hi == lo && (hi >= 0x23 && hi <= 0x27 || hi >= 0x9a && hi <= 0x9e) {
				return grassHill
			}
			return 0
		}
		if hi == lo && hi == 0x88 {
			return gravel
		}
		if hi == lo && hi == 0xbe {
			return sand
		}
		if land {
			return grass
		}
	case strings.HasPrefix(g.ID, "world/GULF"):
		// Broad two-ink sand flats use a pale partner outside the dune
		// ramp. The narrow f2/87 road strips are classified above.
		if !elevated && (p.Colour == 0x8cf9 || p.Colour == 0xf98c || p.Colour == 0x8cf8 || p.Colour == 0xf88c) {
			return sand
		}
		if !land {
			return 0
		}
		if elevated {
			return sandHill
		}
		if hi >= 0xb0 || lo >= 0xb0 {
			return gravel
		}
		return sand
	case strings.HasPrefix(g.ID, "world/ANTC"):
		if elevated {
			if land || hi == lo && hi >= 0xf7 && hi <= 0xfd {
				return snowHill
			}
			return 0
		}
		if hi == lo && hi == 0xf0 {
			return paving
		}
		if land || p.Colour == 0xa689 {
			return snow
		}
	}
	return 0
}

// Limits use zero exclusively for Infinite. Checkerboard averaging is
// independent of texture strength, including outside both fade envelopes.
func (a *Batch) Surfaces(g, w configuration.SurfaceTuning, agl int, tick float64, speed int, heading uint16, hour int, bank string) {
	a.detail = [20]float32{}
	if a.panel || a.portrait {
		return
	}
	feet := float32(max(0, agl)) * 50 / 64
	gain := func(v configuration.SurfaceTuning) float32 {
		if v.Altitude > 0 && feet >= float32(v.Altitude) {
			return 0
		}
		return float32(v.Percent) / 100
	}
	u := &a.detail
	if !g.Disabled {
		u[0], u[1], u[2], u[3] = feet, float32(g.Altitude), float32(g.Range), .122*gain(g)
		switch g.Mode {
		case "On":
			u[4] = 1
		case "Off":
			u[4] = 2
		}
		if g.Slopes {
			u[5] = 1
		}
	}
	if w.Mode != "Pattern" && w.Mode != "Sunlit" || gain(w) == 0 {
		return
	}
	u[8], u[9], u[10], u[11] = feet, float32(w.Altitude), float32(w.Range), gain(w)
	u[6] = 1
	if w.Mode == "Sunlit" {
		u[6] = 2
		// The DOS palette has no solar vector. Keep a low study sun fixed
		// in world axes for this hour. Suppress specular energy in darkness.
		switch bank {
		case "DAY":
			u[7] = 1
		case "GREY":
			u[7] = .28
		}
		angle := float64(hour-12) * math.Pi / 18
		u[14], u[15] = float32(.92*math.Sin(angle)), float32(.92*math.Cos(angle))
		if w.Motion && speed > 0 {
			sin, cos := math.Sincos(-float64(heading) * 2 * math.Pi / 65536)
			travel := (tick / 12) * min(2, float64(speed)/14)
			// Reduce phases by whole repeats before float conversion.
			u[12] = float32(math.Mod(travel*(.0023*cos+.011*sin), 1))
			u[13] = float32(math.Mod(travel*(.0023*sin-.011*cos), 1))
			u[16] = float32(math.Mod(travel*(-.005*cos+.017*sin), 1))
			u[17] = float32(math.Mod(travel*(-.005*sin-.017*cos), 1))
		}
	}
}

// One mip chain per context, first used only for an enabled main view.
func (d *Device) bindMask(unit uint32, id *uint32, data []byte) {
	d.ActiveTexture(unit)
	defer d.ActiveTexture(0x84c0)
	if *id != 0 {
		d.BindTexture(tex, *id)
		return
	}
	d.GenTextures(1, id)
	d.BindTexture(tex, *id)
	d.TexParameteri(tex, 0x2800, 0x2601) // linear
	d.TexParameteri(tex, 0x2801, 0x2703) // linear mipmap linear
	d.TexParameteri(tex, 0x2802, 0x2901) // repeat S/T
	d.TexParameteri(tex, 0x2803, 0x2901)
	var count int32
	d.GetIntegerv(0x821d, &count)
	for i := range count {
		ext := d.GetStringi(0x1f03, uint32(i))
		if ext == "GL_EXT_texture_filter_anisotropic" || ext == "GL_ARB_texture_filter_anisotropic" {
			var limit int32
			d.GetIntegerv(0x84ff, &limit)
			d.TexParameteri(tex, 0x84fe, min(limit, 4))
			break
		}
	}
	d.TexImage2D(tex, 0, 0x8058, 256, 256, 0, 0x1908, 0x1401, unsafe.Pointer(&data[0]))
	d.GenerateMipmap(tex)
}
