//go:build !headless || gl1

package glterrain

import (
	"gunship2000-assets/internal/atmosphere"
	"math"
	"slices"
)

// Weather consumes a published phase in logical ticks, including any smooth
// fraction. Both artistic modes use
// the mission layer selected by the flight presentation.
func (a *Batch) Weather(w atmosphere.Weather, burst bool, tick float64, speed int, heading uint16) {
	w = w.Normalized()
	effect := slices.Index(atmosphere.Effects, w.Force)
	if effect == 0 && burst {
		effect = 3
	}
	a.HideRain = effect == 1 || w.Mode == "Enhanced" && (effect == 2 || effect == 3)
	clear(a.values[44:])
	a.Particles = 0
	if a.panel || w.Mode == "Original" || effect < 2 {
		return
	}
	gains := w.Gains(atmosphere.Effects[effect])
	if gains[0] == 0 {
		return
	}
	// Wind direction uses the same horizontal axes as the flight integrator.
	sin, cos := math.Sincos(-float64(heading) * 2 * math.Pi / 65536)
	wind := float64(speed) * .07 * float64(gains[2])
	count, fall := 0, 0.
	switch effect {
	case 2:
		count, fall = 3500, 142
	case 3:
		count, fall = 6900, 181
		wind *= 1.6
	case 5:
		a.values[47] = 1
		count, fall = 4500, 10
		wind = wind*1.6 + float64(gains[2])
	case 6:
		count, fall = 4400, 27
	case 7:
		count, fall = 9100, 48
		wind = wind*1.75 + float64(gains[2])
	}
	a.Particles = int32(count * gains[1] / 100)
	a.values[44] = float32(effect)
	a.values[45] = float32(tick / 12 * float64(gains[3]) / 50)
	a.values[46] = float32(gains[0]) * .01
	a.values[48] = float32(sin * wind)
	a.values[49] = float32(-fall)
	a.values[50] = float32(cos * wind)
}

// ModulateWeather adjusts falling velocity separately from the common time
// base, leaving lateral drift, intensity and particle count independent.
func (a *Batch) ModulateWeather(weight, fall float32, cool bool) {
	a.values[46] *= weight
	a.values[49] *= fall
	if cool {
		a.values[47] = 1
	}
}

// A spare component carries a simultaneous fog layer independently
// of the particles, including when Rain intensity is zero.
func (a *Batch) GroundFog(w atmosphere.Weather) {
	if !a.panel {
		a.values[51] = float32(w.Gains("Fog")[0]) * .01
	}
}

// LocalDust uses 64 vertical units per 50 feet. Nearby strokes vanish
// above 304.8 metres, independently of the drifting surface veil.
func (a *Batch) LocalDust(height int) {
	if a.values[44] != 5 {
		return
	}
	points := [...]struct {
		h      int
		amount float32
	}{{128, 1}, {320, .90}, {640, .60}, {960, .25}, {1280, 0}}
	for i := 1; i < len(points); i++ {
		lo, hi := points[i-1], points[i]
		if height < hi.h {
			t := float32(max(height-lo.h, 0)) / float32(hi.h-lo.h)
			a.values[47] = lo.amount + (hi.amount-lo.amount)*t*t*(3-2*t)
			return
		}
	}
	a.values[47] = 0
	a.Particles = 0
}

func (a *Batch) SkyLight(amount float32) {
	if a.values[44] == 3 {
		a.values[47] = amount
	}
}
