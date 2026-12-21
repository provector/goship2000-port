package controllers

import "math"

// The order matches the Advanced Axis page. Negative/positive are logical
// flight directions, independent of which way the physical trigger moves.
type SplitAxis struct {
	ID, Label, Axis string
	Positive        bool
}

var SplitAxes = [...]SplitAxis{
	{"split.yaw_left", "Yaw / Rotor Left Axis", "flight.yaw", false},
	{"split.yaw_right", "Yaw / Rotor Right Axis", "flight.yaw", true},
	{"split.collective_raise", "Collective Raise Axis", "flight.collective", true},
	{"split.collective_lower", "Collective Lower Axis", "flight.collective", false},
	{"split.pitch_forward", "Pitch Forward Axis", "flight.pitch", false},
	{"split.pitch_back", "Pitch Back Axis", "flight.pitch", true},
	{"split.roll_left", "Roll / Bank Left Axis", "flight.roll", false},
	{"split.roll_right", "Roll / Bank Right Axis", "flight.roll", true},
}

func splitAction(id string) (Action, bool) {
	for _, d := range SplitAxes {
		if d.ID == id {
			return Action{ID: id, Label: d.Label, Category: "Flight", Contexts: []string{"flight"}, Status: "supported"}, true
		}
	}
	return Action{}, false
}

var splitPairs = func() map[string][2]string {
	out := map[string][2]string{}
	for _, d := range SplitAxes {
		pair := out[d.Axis]
		if d.Positive {
			pair[1] = d.ID
		} else {
			pair[0] = d.ID
		}
		out[d.Axis] = pair
	}
	return out
}()

func hasSplit(p Profile, axis string) bool {
	pair := splitPairs[axis]
	return p.Bindings[pair[0]].Control != nil || p.Bindings[pair[1]].Control != nil
}

// Travel uses normalized SDL coordinates from the same backend as capture.
func (c Control) travel(s State) float64 {
	if c.Index < 0 || c.Index >= len(s.Axes) {
		return 0
	}
	sign := float64(c.Sign)
	span := c.Span
	if span == 0 {
		span = 1 - sign*c.Rest
	}
	v := (s.Axes[c.Index] - c.Rest) * sign / span
	if math.IsNaN(v) {
		return 0
	}
	return max(0, min(1, v))
}

// Active applies hysteresis only to newly captured travel bindings. Historical
// endpoints retain their fixed 95% test, including their release behaviour.
func (c Control) Active(s State, threshold int, previous bool) bool {
	if c.Kind != "axis_travel" {
		return c.Held(s)
	}
	v := c.travel(s) * 100
	if previous {
		return v > float64(threshold-5)+1e-9
	}
	return v >= float64(threshold)-1e-9
}

func (c Config) ButtonThreshold() int {
	if c.AxisButtonThreshold == 0 {
		return 50
	}
	return c.AxisButtonThreshold
}

func (p Profile) Deadzone(id string) int {
	if n, ok := p.Deadzones[id]; ok {
		return n
	}
	switch id {
	case "split.collective_raise", "split.collective_lower":
		return 0
	case "flight.collective":
		source, _ := CollectiveSource(p)
		if source == "slider" || CollectiveMode(p) == "absolute" {
			return 0
		}
	}
	return 5
}
func NewDeadzones() map[string]int {
	return map[string]int{"flight.pitch": 5, "flight.roll": 5, "flight.collective": 0, "flight.yaw": 5}
}

func trimTravel(v float64, percent int) float64 {
	d := float64(percent) / 100
	return max(0, (v-d)/(1-d))
}

func analogueValue(p Profile, id string, s State, absolute, configured bool) float64 {
	b := p.Bindings[id]
	v := 0.0
	if b.Kind != "axis" && hasSplit(p, id) {
		for side, key := range splitPairs[id] {
			if c := p.Bindings[key].Control; c != nil {
				t := c.travel(s)
				if configured {
					t = trimTravel(t, p.Deadzone(key))
				}
				if side == 0 {
					v -= t
				} else {
					v += t
				}
			}
		}
	} else {
		b.Invert = false
		v = b.Value(s, true)
		if n, ok := p.Deadzones[id]; configured && ok && b.Kind == "axis" {
			slider := false
			if id == "flight.collective" {
				source, _ := CollectiveSource(p)
				slider = source == "slider"
			}
			if slider {
				// Flatten both physical endpoints; the centre remains continuous.
				v = max(-1, min(1, v/(1-float64(n)/100)))
			} else {
				v = math.Copysign(trimTravel(math.Abs(v), n), v)
			}
		} else if configured && !absolute && math.Abs(v) <= PreviewDeadZone {
			v = 0
		}
		if p.AxisConvention == "native-v1" && b.Kind == "axis" && id == "flight.collective" {
			v = -v
		}
	}
	if p.Bindings[id].Invert {
		v = -v
	}
	return v
}
