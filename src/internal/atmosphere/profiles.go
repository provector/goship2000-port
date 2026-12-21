package atmosphere

import (
	"fmt"
	"math"
	"slices"
)

const (
	Reference = 9 * 8192
	Step      = 1024 // 0.128 NAV km
)

var Names = [...]string{"Excellent", "Good", "Limited", "Poor"}
var Curves = [...]string{"Smooth", "Linear", "Dense"}

// Distances stay in native units. Only labels round to kilometres.
type Profile struct {
	Start   float64 `json:"start"`
	Full    float64 `json:"full"`
	Maximum float64 `json:"maximum"`
	Curve   string  `json:"curve"`
}
type Profiles [4]Profile

func Trials() Profiles {
	return Profiles{{7 * 8192, 10 * 8192, 100, "Smooth"}, {6 * 8192, Reference, 65, "Smooth"}, {0, 24576, 65, "Smooth"}, {0, 16384, 90, "Smooth"}}
}

// Software keeps the previous Modern defaults. Explicit user profiles and
// the older percentage configuration remain shared, as in GL5d.
func (s Settings) Software() Settings {
	test := s.Normalized()
	test.Force = "Automatic"
	if test == Defaults() {
		s.Profiles = Profiles{{7 * 8192, 10 * 8192, 100, "Smooth"}, {6 * 8192, Reference, 40, "Smooth"}, {16384, 44032, 64, "Smooth"}, {0, 20480, 78, "Smooth"}}
	}
	return s
}

// Keep old saves round-trippable. A custom pre-profile setting is expanded
// exactly once on edit. No subsequent change derives one profile from another.
func (s Settings) Independent() Profiles {
	s = s.Normalized()
	if s.Profiles != (Profiles{}) {
		return s.Profiles
	}
	s.Force = "Automatic"
	if s == Defaults() {
		return Trials()
	}
	return s.Legacy()
}
func (s Settings) Legacy() Profiles {
	a := Trials()
	a[0].Maximum = 0
	for i, v := range [...]int{s.GoodStart, s.LimitedStart, s.PoorStart} {
		strength := float64(min(10000, s.Maximum*(100+(i-1)*s.Divergence))) / 100
		a[i+1] = Profile{float64(v*Reference) / 100, Reference, strength, "Smooth"}
	}
	return a
}
func (p Profile) Weight(u float64) float64 {
	switch p.Curve {
	case "Linear":
		return u
	case "Dense":
		return -math.Expm1(-4*u*u) / -math.Expm1(-4)
	}
	return u * u * (3 - 2*u)
}
func (p Profile) DistanceLabels() (string, string) {
	return fmt.Sprintf("%.3f km", p.Start/8000), fmt.Sprintf("%.3f km", p.Full/8000)
}

// Give the first 1.536 NAV kilometres half-step precision. Beyond 9.728
// km the control advances twice as fast, retaining the original range.
func distanceLevel(d float64) float64 {
	u := d / Step
	return min(2*u, 12+u, 50+u/2)
}
func nativeDistance(v int) float64 {
	x := float64(v)
	return Step * max(x/2, x-12, 2*x-100)
}
func (p *Profile) SetLevel(i, v int) {
	v = max(0, min(100, v))
	switch i {
	case 0:
		// Keep the other endpoint fixed until crossed. Move it one notch
		// ahead on collision so that the profile does not silently turn off.
		v = min(v, 99)
		p.Start = nativeDistance(v)
		if p.Start >= p.Full && v > 0 {
			p.Full = nativeDistance(v + 1)
		}
	case 1:
		p.Full = nativeDistance(v)
		if p.Start >= p.Full {
			p.Start = nativeDistance(max(0, v-1))
		}
	case 2:
		p.Maximum = float64(v)
	}
}
func (p Profile) Level(i int) int {
	return int(math.Round([...]float64{distanceLevel(p.Start), distanceLevel(p.Full), p.Maximum}[i]))
}
func (a Profiles) normalized() Profiles {
	if a == (Profiles{}) {
		return a
	}
	for i, p := range a {
		if !(p.Start >= 0 && p.Start <= p.Full && p.Full <= 100*Step && p.Maximum >= 0 && p.Maximum <= 100) || !slices.Contains(Curves[:], p.Curve) {
			a[i] = Trials()[i]
		}
	}
	return a
}
