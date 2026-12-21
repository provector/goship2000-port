package controllers

import (
	"fmt"
	"math"
)

// Capture listens for a change from a fresh baseline. Held-at-start controls
// must release first; absolute throttle position alone is never a gesture.
type axisGuard struct {
	rest float64
	sign int8
}

type Capture struct {
	ignoredAxes   map[int]axisGuard
	knownAxes     map[Control]Control
	first         *Control
	Action        string
	Baseline      State
	blocked       map[Control]bool
	excursions    []float64
	centeredAgain []bool
	Negative      *Control
	Done          bool
	Binding       Binding
	Prompt        string
}

func NewCapture(id string, s State) *Capture {
	a, _ := ActionByID(id)
	p := "Press and release one control, or hold it and press a second"
	if a.Axis {
		p = "Move an axis, or press " + PairPrompt(id, false) + " control"
	}
	c := &Capture{Action: id, Baseline: cloneState(s), blocked: map[Control]bool{}, Prompt: p}
	for _, v := range discrete(s) {
		if v.Held(s) || v.Kind == "hat" && s.Hats[v.Index] != 0 {
			c.blocked[v] = true
		}
	}
	for i := 0; i < 2; i++ {
		k := Control{Kind: "key_modifier", Index: i}
		if k.Held(s) {
			c.blocked[k] = true
		}
	}
	if !a.Axis {
		c.excursions = make([]float64, len(s.Axes))
		c.centeredAgain = make([]bool, len(s.Axes))
	}
	if _, split := splitAction(id); split {
		c.Prompt = "From rest, move the intended axis fully and release it"
	}
	return c
}
func cloneState(s State) State {
	return State{append([]float64(nil), s.Axes...), append([]bool(nil), s.Buttons...), append([]uint8(nil), s.Hats...), s.KeyboardModifiers}
}
func discrete(s State) []Control {
	var out []Control
	for i := range s.Buttons {
		out = append(out, Control{Kind: "button", Index: i})
	}
	for i := range s.Hats {
		for _, d := range []uint8{1, 2, 4, 8, 3, 6, 9, 12} {
			out = append(out, Control{Kind: "hat", Index: i, Direction: d})
		}
	}
	return out
}
func (c *Capture) Update(s State) (Binding, bool) {
	if c.Done {
		return c.Binding, true
	}
	for i, guard := range c.ignoredAxes {
		if i >= len(s.Axes) {
			continue
		}
		delta := s.Axes[i] - guard.rest
		crossed := float64(guard.sign)*delta < 0
		if math.Abs(delta) < .12 || crossed {
			delete(c.ignoredAxes, i)
			c.Baseline.Axes[i] = s.Axes[i]
			if crossed {
				c.Baseline.Axes[i] = guard.rest
			}
		}
	}
	a, _ := ActionByID(c.Action)
	if _, split := splitAction(c.Action); !a.Axis && !split {
		return c.digital(s)
	}
	if a.Axis && c.Negative == nil {
		best := -1
		delta := CaptureThreshold
		for i, v := range s.Axes {
			if _, ignore := c.ignoredAxes[i]; ignore {
				continue
			}
			if i >= len(c.Baseline.Axes) {
				continue
			}
			d := math.Abs(v - c.Baseline.Axes[i])
			if d > delta {
				best = i
				delta = d
			}
		}
		if best >= 0 {
			c.Done = true
			c.Binding = Binding{Kind: "axis", Axis: best}
			return c.Binding, true
		}
	}
	if !a.Axis {
		for i, v := range s.Axes {
			if _, ignored := c.ignoredAxes[i]; ignored || i >= len(c.excursions) {
				continue
			}
			rest := c.Baseline.Axes[i]
			delta := v - rest
			if math.Abs(delta) > math.Abs(c.excursions[i]) {
				c.excursions[i] = delta
			}
			peak := c.excursions[i]
			if math.Abs(peak) < 0.5 {
				continue
			}
			sign := int8(1)
			if peak < 0 {
				sign = -1
			}
			end := rest + peak
			atRail := end*float64(sign) >= .995
			if math.Abs(delta) > .08 && (math.Abs(rest) > PreviewDeadZone || !atRail) {
				// A stick held at opening may first cross to the other end,
				// then recenter and deliberately move again from neutral.
				if math.Abs(v) <= PreviewDeadZone && atRail {
					c.centeredAgain[i] = true
				}
				if !c.centeredAgain[i] || v*float64(sign) < .95 {
					continue
				}
				rest = 0
			}
			control := Control{Kind: "axis_travel", Index: i, Rest: rest, Sign: sign}
			// Some reversed triggers run from +1 to 0. The return stroke
			// establishes their usable span without assuming a signed axis.
			if !atRail {
				control.Span = math.Abs(peak)
			}
			c.Binding = Binding{Kind: "control", Control: &control}
			c.Done = true
			return c.Binding, true
		}
	}
	if _, split := splitAction(c.Action); split {
		return Binding{}, false
	}
	for _, v := range discrete(s) {
		held := v.Held(s)
		if c.blocked[v] {
			if !held && (v.Kind != "hat" || s.Hats[v.Index] == 0) {
				delete(c.blocked, v)
			}
			continue
		}
		if !held || v.Held(c.Baseline) {
			continue
		}
		c.blocked[v] = true
		if c.Negative == nil {
			q := v
			c.Negative = &q
			c.Prompt = fmt.Sprintf("Release, then press %s control", PairPrompt(c.Action, true))
			c.Baseline = cloneState(s)
			return Binding{}, false
		}
		if *c.Negative == v {
			continue
		}
		if c.Negative.Held(s) {
			continue
		}
		q := v
		c.Done = true
		c.Binding = Binding{Kind: "pair", Negative: c.Negative, Positive: &q}
		return c.Binding, true
	}
	c.Baseline.Buttons = append(c.Baseline.Buttons[:0], s.Buttons...)
	c.Baseline.Hats = append(c.Baseline.Hats[:0], s.Hats...)
	return Binding{}, false
}

// SuppressAxis consumes the prior completing movement only. Other axes and
// genuinely new discrete edges remain live while that axis returns or is parked.
func (c *Capture) SuppressAxis(i int, baseline float64) {
	c.guardDirection(i, baseline, 0)
}

// Digital capture has no clock. A single resolves on release, and a chord
// resolves on its second observed press. Ambiguous simultaneous edges drain.
func (c *Capture) digital(s State) (Binding, bool) {
	var fresh []Control
	inputs := discrete(s)
	for i := 0; i < 2; i++ {
		inputs = append(inputs, Control{Kind: "key_modifier", Index: i})
	}
	for _, v := range inputs {
		if !v.Held(s) {
			if v.Kind != "hat" || s.Hats[v.Index] == 0 {
				delete(c.blocked, v)
			}
		} else if !c.blocked[v] {
			fresh = append(fresh, v)
			c.blocked[v] = true
		}
	}
	for i, rest := range c.Baseline.Axes {
		if _, ignore := c.ignoredAxes[i]; ignore || i >= len(s.Axes) {
			continue
		}
		delta := s.Axes[i] - rest
		peak := c.excursions[i]
		if math.Abs(delta) < .08 {
			c.excursions[i] = 0
			continue
		}
		if math.Abs(delta) > math.Abs(peak) {
			c.excursions[i] = delta
		}
		if math.Abs(delta) < .5 || math.Abs(peak) >= .5 {
			continue
		}
		sign := int8(1)
		if delta < 0 {
			sign = -1
		}
		fresh = append(fresh, Control{Kind: "axis_travel", Index: i, Rest: rest, Sign: sign})
	}
	finish := func(v Control) (Binding, bool) {
		if known, ok := c.knownAxes[v.signal()]; ok {
			m := v.Modifier
			v = known
			v.Modifier = m
		}
		c.Binding = Binding{Kind: "control", Control: &v}
		c.Done = true
		return c.Binding, true
	}
	if c.first != nil {
		first := *c.first
		if first.Kind == "axis_travel" {
			// Preserve the measured extent of triggers whose travel stops short of a rail.
			delta := (s.Axes[first.Index] - first.Rest) * float64(first.Sign)
			if delta > first.Span {
				c.first.Span = delta
				first.Span = delta
			}
			if (first.Rest*float64(first.Sign) + first.Span) >= .995 {
				first.Span = 0
			}
			if delta < .08 {
				return finish(first)
			}
		} else if !first.Held(s) {
			if first.Kind == "key_modifier" {
				c.first = nil
				c.Prompt = "Press and release one control, or hold it and press a second"
				return Binding{}, false
			}
			return finish(first)
		}
		if len(fresh) == 1 && fresh[0].Kind != "key_modifier" && fresh[0].signal() != first.signal() {
			action := fresh[0]
			if known, ok := c.knownAxes[first.signal()]; ok {
				first = known
			}
			// A second trigger is still moving when the combination resolves.
			// Use its known range or the SDL rail, never the first sampled displacement.
			action.Modifier = &first
			return finish(action)
		}
	} else if len(fresh) == 1 {
		c.first = &fresh[0]
		if c.first.Kind == "axis_travel" {
			c.first.Span = math.Abs(c.excursions[c.first.Index])
		}
		c.Prompt = c.first.String() + " held. Release for a single or press another control."
		if c.first.Kind == "key_modifier" {
			c.Prompt = c.first.String() + " held. Press a controller input, or release to retry."
		}
	}
	return Binding{}, false
}

func (c *Capture) guardDirection(i int, rest float64, sign int8) {
	if c.ignoredAxes == nil {
		c.ignoredAxes = make(map[int]axisGuard)
	}
	c.ignoredAxes[i] = axisGuard{rest, sign}
}

// GuardHeldAxes uses known trigger resting positions to distinguish release
// from a new gesture when SETUP opens while a trigger is displaced.
func (c *Capture) GuardHeldAxes(p Profile, threshold int, attached []float64) {
	a, _ := ActionByID(c.Action)
	if _, split := splitAction(c.Action); a.Axis || split {
		return
	}
	// A profile supplies reliable rest information for previously assigned axes.
	c.knownAxes = make(map[Control]Control)
	guard := func(b Binding) {
		for _, v := range b.physicalControls() {
			if v.Kind == "axis_endpoint" && v.Held(c.Baseline) {
				c.guardDirection(v.Index, 0, v.Sign)
			}
			if v.Kind != "axis_travel" {
				continue
			}
			old, ok := c.knownAxes[v.signal()]
			if !ok || v.Rest < old.Rest || v.Rest == old.Rest && v.Span < old.Span {
				c.knownAxes[v.signal()] = v
			}
			if v.Active(c.Baseline, threshold, true) {
				c.guardDirection(v.Index, v.Rest, v.Sign)
			}
		}
	}
	for _, b := range p.Bindings {
		guard(b)
	}
	for _, b := range p.AxisButtons {
		guard(b)
	}
	// A single calibrated half also tells us where the opposite half
	// releases. Attachment may itself have occurred with that half held.
	for i, value := range c.Baseline.Axes {
		if _, guarded := c.ignoredAxes[i]; guarded {
			continue
		}
		pos, pKnown := c.knownAxes[Control{Kind: "axis_endpoint", Index: i, Sign: 1}]
		neg, nKnown := c.knownAxes[Control{Kind: "axis_endpoint", Index: i, Sign: -1}]
		switch {
		case pKnown && !nKnown && pos.Rest-value >= .5:
			c.guardDirection(i, pos.Rest, -1)
		case nKnown && !pKnown && value-neg.Rest >= .5:
			c.guardDirection(i, neg.Rest, 1)
		case !pKnown && !nKnown && i < len(attached) && math.Abs(attached[i]-value) >= .5:
			c.SuppressAxis(i, attached[i])
		}
	}

}

// InProgress distinguishes an intentional gesture from an idle capture.
// The graphical inactivity timer must never interrupt an accepted first press.
func (c *Capture) InProgress() bool {
	if c.first != nil || c.Negative != nil {
		return true
	}
	if _, split := splitAction(c.Action); split {
		for _, travel := range c.excursions {
			if math.Abs(travel) >= 0.5 {
				return true
			}
		}
	}
	return false
}
