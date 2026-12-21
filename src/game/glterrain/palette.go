//go:build !headless || gl1

package glterrain

import (
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/atmosphere"
	"image/color"
	"unsafe"
)

type paletteCache struct {
	cache     r.FogPalette
	valid     bool
	level     int
	rangeInfo [4]float32
	blend     [4]float32
	v         r.Visibility
	prefs     atmosphere.Settings
	pixels    [16 * 1024]byte
}

// The first 200 rows retain all four full-row seeds. Two zero-state
// prefixes support arbitrary clipped pair origins. Six packed 2-bit frames
// share the original palette and tile distribution.
func patternAtlas(f *world.TerrainFeedback) [][4]byte {
	buf := make([][4]byte, 320*400)
	for y := range 200 {
		for seed := range byte(4) {
			a, h := seed, seed^3
			for x := y * 320; x < (y+1)*320; x += 2 {
				a, h = a^((h^f.Low2(x))&3), a
				buf[x][seed] = a
				buf[x+1][seed] = h
			}
		}
		for parity := range 2 {
			var a, h byte
			for u := parity; u+1 < 320; u += 2 {
				x := y*320 + u
				a, h = a^h^(f.Low2(x)&3), a
				buf[64000+x][parity] = a
				buf[64000+x+1][parity] = h
			}
		}
	}
	for i := range 64000 {
		for j, dx := range [...]int{0, 7, 23, 41, 71, 97} {
			// Each phase is a permutation on a row; no per-frame regeneration.
			x := (i%320 + dx) % 320
			buf[64000+i][2+j/4] |= buf[i/320*320+x][0] << (2 * (j % 4))
		}
	}
	return buf
}

func (d *Device) Patterns(f *world.TerrainFeedback) error {
	if d.patterns != 0 || !f.Ready() {
		return nil
	}
	buf := patternAtlas(f)
	d.GenTextures(1, &d.patterns)
	d.image(d.patterns, 320, 400, unsafe.Pointer(&buf[0]))
	return d.Check()
}

func (d *Device) Lighting(p color.Palette, v r.Visibility, prefs atmosphere.Settings, terrain int) {

	var colors [1024]byte
	for i, c := range p {
		red, g, b, _ := c.RGBA()
		j := 4 * i
		colors[j], colors[j+1], colors[j+2], colors[j+3] = byte(red>>8), byte(g>>8), byte(b>>8), 255
	}
	f := &d.fog
	if f.valid && f.level == terrain && colors == d.colors && f.v == v && f.prefs == prefs {
		return
	}
	profile := v.Profile(prefs, terrain)
	bands := f.cache.Bands(profile, p)
	start := float32(-1)
	f.level = terrain
	f.rangeInfo = [4]float32{}
	f.blend = [4]float32{}
	if bands != nil {
		start = float32(profile.Start)
		f.rangeInfo[0] = float32(profile.Full)
		// Short profiles need continuous RGB on ordinary surfaces. Ease
		// the correction out for very long ramps to retain the historical
		// indexed reference. Never cut geometry or switch policy at 3 cells.

		f.blend[0] = float32(profile.Maximum / 100)
		switch profile.Curve {
		case "Linear":
			f.blend[1] = 1
		case "Dense":
			f.blend[1] = 2
		}
		if v == r.Poor || v == r.Limited {
			f.blend[2] = float32(max(0., min(1., (8*8192-(profile.Full-profile.Start))/(2*8192))))
			// Keep longer custom Limited ramps on the indexed path.
			if v == r.Limited {
				u := float32(max(0., min(1., (27648-(profile.Full-profile.Start))/3072)))
				f.blend[2] = u * u * (3 - 2*u)
			}
			f.rangeInfo[3] = f.blend[0] * f.blend[2]
		}
		if v == r.Excellent {
			f.rangeInfo[3] = float32(profile.Maximum / 100)
		}
		if v == r.Excellent && terrain == 9 {
			f.rangeInfo[1] = 1
		}
		// Short fog ranges expose visible palette steps. Allow smooth RGB
		// interpolation between adjacent bands while retaining indexed remaps.
		if v != r.Poor && v != r.Limited && profile.Full-profile.Start < 3*8192 {
			f.rangeInfo[2] = 1
		}
	}
	if bands == nil {
		d.Palette(colors)
	} else {
		d.colors = colors
		for k, band := range bands {
			for i, x := range band {
				off := k*1024 + i*4
				copy(f.pixels[off:off+4], colors[int(x)*4:])
				// Indexed destination operations occur after atmosphere.
				// Keep the exact mapped ink in the unused alpha of fog rows.
				if k != 0 {
					f.pixels[off+3] = x
				}
			}
		}
		d.image(d.palette, 256, 16, unsafe.Pointer(&f.pixels[0]))
	}
	d.onset = start
	f.valid, f.v, f.prefs = true, v, prefs
}
func (d *Device) Unload() { d.release() }
func (t *Target) Texture() uint32 {
	if t.ready {
		return t.composed
	}
	return t.texture
}
