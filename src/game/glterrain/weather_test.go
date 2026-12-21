//go:build !headless || gl1

package glterrain

import (
	"gunship2000-assets/internal/atmosphere"
	"testing"
)

func TestWeatherPhaseAndIsolation(t *testing.T) {
	var a Batch
	w := atmosphere.Original()
	a.Weather(w, true, 257, 17, 120)
	if a.HideRain || a.Particles != 0 {
		t.Fatal("original")
	}
	w.Mode = "Enhanced"
	a.Weather(w, false, 257, 17, 120)
	if a.HideRain || a.Particles != 0 {
		t.Fatal("inactive")
	}
	a.Weather(w, true, 257, 17, 120)
	b := a.values
	if !a.HideRain || a.Particles == 0 {
		t.Fatal("storm")
	}
	a.Weather(w, true, 257, 17, 120)
	if a.values != b {
		t.Fatal("redraw")
	}
	w.Mode = "Combined"
	a.Weather(w, true, 257, 17, 120)
	if a.HideRain || a.values != b {
		t.Fatal("combined")
	}
	a.panel = true
	a.Weather(w, true, 257, 17, 120)
	if a.Particles != 0 || a.values[44] != 0 {
		t.Fatal("panel")
	}
}
func TestWeatherFallOnly(t *testing.T) {
	for _, speed := range []int{0, 17, 160, 320} {
		for _, rate := range []float32{.9, 1, 1.1} {
			var a Batch
			w := atmosphere.Original()
			w.Mode = "Combined"
			w.Force = "Rain"
			w.Speed = speed
			a.Weather(w, false, 12, 17, 49152)
			base := a.values
			a.ModulateWeather(1, rate, false)
			if a.values[48] <= 0 || a.values[48] != base[48] || a.values[49] != base[49]*rate || a.values[45] != float32(float64(speed)/50) || a.Particles != 7000 {
				t.Fatal(speed, rate)
			}
			w.Force = "Blizzard"
			w.Density = 360
			a.Weather(w, false, 12, 17, 49152)
			if a.Particles != 32760 {
				t.Fatal(a.Particles)
			}
		}
	}
}

func TestWeatherLocalDust(t *testing.T) {
	w := atmosphere.Original()
	w.Mode = "Combined"
	w.Force = "Sandstorm"
	var b Batch
	for h, want := range map[int]float32{0: 1, 128: 1, 320: .90, 640: .6, 960: .25, 1280: 0, 1856: 0} {
		b.Weather(w, false, 365, 24, 0)
		strength := b.values[46]
		b.LocalDust(h)
		if b.values[47] != want || b.values[46] != strength || (b.Particles == 0) != (h >= 1280) {
			t.Fatal(h, b.values)
		}
	}
}

func TestSkyPulseLeavesPrecipitationUnchanged(t *testing.T) {
	for _, mode := range []string{"Enhanced", "Combined"} {
		w := atmosphere.Original()
		w.Mode = mode
		w.Force = "Storm"
		var a Batch
		last := float32(0)
		for n := range 120 {
			a.Weather(w, false, 780+float64(n)/5, 17, 8192)
			a.ModulateWeather(1, 1.1, false)
			base := a.values
			a.SkyLight([...]float32{0, 0, .042, .078, .043, .019, .006, 0, 0, 0, 0, 0}[n/10])
			if a.Particles != 13800 || a.values[45] <= last || a.HideRain != (mode == "Enhanced") {
				t.Fatal(n, a.Particles, a.values[45])
			}
			last = a.values[45]
			a.values[47] = 0
			if a.values != base {
				t.Fatal("particle uniforms changed", n)
			}
		}
	}
}
