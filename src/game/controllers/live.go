package controllers

import "math"

// Live is a read-only input session. No configuration or profile is rewritten.
// The caller polls on its own input thread; there are no background workers.
type Live struct {
	KeyboardModifiers uint8
	TraceInput        bool
	Config            Config
	backend           Backend
	epoch             string
	instance          int32
	connected         bool
	focused           bool
	profile           string
	claims            map[Control]chordClaim
	pressed           map[Control]bool
	blocked           map[Control]bool
	axisBlocked       [4]bool
	gpsBlocked        [4]bool
	gpsProfile        *gpsAxisProfile
}

// Key modifiers have no standalone command. Only a profile that uses one
// takes ownership of that key from the ordinary "any key" handling.
func (l *Live) UsesKeyboardModifier(index int) bool {
	p := l.Config.Profiles[l.Config.Selected]
	for _, bindings := range []map[string]Binding{p.Bindings, p.AxisButtons} {
		for _, b := range bindings {
			for _, c := range b.Uses() {
				if m := c.Modifier; m != nil && m.Kind == "key_modifier" && m.Index == index {
					return true
				}
			}
		}
	}
	return false
}

// LiveSample contains logical bindings, not OS keys. Discrete controls re-arm
// independently after a context, focus or device change.
type LiveSample struct {
	ReturnedFromGPS               bool
	RawCollective                 float64 // SDL backend normalized axis before binding/inversion.
	HasRawCollective, RawIRButton bool
	PointerAxes                   [2]int16
	RoleInvert                    [4]bool
	PairInvert                    [4]bool
	Down                          map[string]bool
	Axes                          [4]int16 // pitch, roll, collective, yaw; signed native range -127..127
	Bound                         [4]bool
	Directions                    [4][2]bool // negative, positive; preserves two-opposites ownership
	Lever                         uint16     // full physical range 0..65535, without a central dead zone
	Mode                          string
	Slider                        bool
	Absolute                      bool
	Connected                     bool
	Reset                         bool
	Source                        string
	SourceReason                  string
	Status                        string
}

func NewLive(c Config, b Backend) *Live {
	return &Live{Config: Clone(c), backend: b, instance: -1, pressed: map[Control]bool{}, blocked: map[Control]bool{}}
}
func (l *Live) Close() {
	if l.backend != nil {
		l.backend.Close()
		l.backend = nil
	}
}

func (l *Live) Poll(epoch string, focused bool) LiveSample {
	return l.PollFlight(epoch, focused, false)
}

// PollFlight selects the collective interpretation before applying calibration
// and the focus/reconnect gate. The saved device profile remains read-only.
func (l *Live) PollFlight(epoch string, focused, realistic bool) LiveSample {
	return l.PollFlightGPS(epoch, focused, realistic, GPSNone)
}

// A GPS visit may keep only the four flight axes under their original
// physical mapping. Changes to a menu-only binding do not affect these axes.
type gpsAxisProfile struct {
	selected, convention, source, mode string
	axes                               [4]Binding
	split                              [8]Control
	zones                              [12]int
}

func (l *Live) flightAxisProfile() gpsAxisProfile {
	p := l.Config.Profiles[l.Config.Selected]
	g := gpsAxisProfile{selected: l.Config.Selected, convention: p.AxisConvention, source: p.CollectiveSource, mode: p.CollectiveMode}
	for i, id := range Basic[:4] {
		g.axes[i] = p.Bindings[id]
		if n, ok := p.Deadzones[id]; ok {
			g.zones[i] = n + 1
		}
	}
	for i, d := range SplitAxes {
		if c := p.Bindings[d.ID].Control; c != nil {
			g.split[i] = *c
		}
		g.zones[i+4] = p.Deadzone(d.ID)
	}
	return g
}

type GPSAxisTransition uint8

const (
	GPSNone GPSAxisTransition = iota
	GPSEnter
	GPSLeave
	GPSDiscard
)

// PollFlightGPS keeps a flight binding's eligibility separate from the map's
// pointer and button release gates. Only the same uninterrupted sortie supplies
// a paired entry and return.
func (l *Live) PollFlightGPS(epoch string, focused, realistic bool, transition GPSAxisTransition) LiveSample {
	return l.PollBindings(epoch, focused, realistic, transition, nil)
}

// PollBindings admits chords for commands handled by the current dispatcher.
func (l *Live) PollBindings(epoch string, focused, realistic bool, transition GPSAxisTransition, eligible func(string) bool) LiveSample {
	o := LiveSample{Down: map[string]bool{}}
	if l.backend == nil || l.Config.Selected == "" {
		l.gpsProfile = nil
		l.connected = false
		clear(l.claims)
		return o
	}
	s, e := l.backend.Poll()
	if e != nil {
		o.Status = e.Error()
	} else if s.Error != "" {
		o.Status = s.Error
	}
	d, ok, why := Resolve(l.Config, s, -1)
	state, has := s.States[d.Instance]
	state.KeyboardModifiers = l.KeyboardModifiers
	ok = ok && has && e == nil
	if !ok || !l.connected || d.Instance != l.instance {
		clear(l.pressed)
		clear(l.blocked)
	}
	continuous := ok && l.connected && focused && l.focused && d.Instance == l.instance
	changed := l.profile != l.Config.Selected || epoch != l.epoch || ok != l.connected || ok && d.Instance != l.instance || focused != l.focused
	if !continuous || transition == GPSDiscard || (changed && transition == GPSNone) {
		l.gpsProfile = nil
	}
	if continuous && transition == GPSEnter {
		p := l.flightAxisProfile()
		l.gpsProfile = &p
		l.gpsBlocked = l.axisBlocked
	}
	if l.gpsProfile != nil && *l.gpsProfile != l.flightAxisProfile() {
		l.gpsProfile = nil
	}
	if transition == GPSLeave {
		o.ReturnedFromGPS = continuous && l.gpsProfile != nil
		l.gpsProfile = nil
	}
	l.profile = l.Config.Selected
	l.focused = focused
	l.epoch, l.connected = epoch, ok
	if ok {
		l.instance = d.Instance
	}
	o.Connected, o.Reset = ok, changed || !focused
	if !ok {
		if o.Status == "" {
			o.Status = why
		}
		return o
	}
	p := l.Config.Profiles[l.Config.Selected]
	if l.TraceInput {
		b := p.Bindings["flight.collective"]
		if b.Kind == "axis" && b.Axis >= 0 && b.Axis < len(state.Axes) {
			o.RawCollective = state.Axes[b.Axis]
			o.HasRawCollective = true
		}
		ir, conflict := EffectiveBinding(p, "weapon.ir_jammer")
		o.RawIRButton = !conflict && ir.Control != nil && ir.Control.Held(state)
	}
	source, reason := CollectiveSource(p)
	mode := CollectiveMode(p)
	if realistic {
		mode = "absolute"
	}
	o.Source, o.SourceReason = source, reason
	o.Mode, o.Slider, o.Absolute = mode, source == "slider", mode == "absolute"
	// Suppress physical controls, not just action IDs: one held trigger cannot
	// activate a different binding in the destination context.
	held := l.digitalBindings(p, state, changed || !focused || transition == GPSDiscard, eligible)
	if !focused {
		return o
	}
	for _, a := range AdvancedActions() {
		if a.Axis || a.Status == "deferred" {
			continue
		}
		b, conflict := EffectiveBinding(p, a.ID)
		if conflict {
			o.Status = "Conflicting legacy selector assignments; resolve in SETUP"
			continue
		}
		o.Down[a.ID] = b.Kind == "control" && held(a.ID, b.Control)
	}
	for i, id := range []string{"flight.pitch", "flight.roll", "flight.collective", "flight.yaw"} {
		b := p.Bindings[id]
		if b.Kind == "axis" || hasSplit(p, id) {
			absolute := i == 2 && (mode == "absolute" || source == "slider")
			v := AxisValue(p, id, state, absolute)
			if p.AxisConvention == "native-v1" {
				o.RoleInvert[i] = b.Invert
				if b.Invert {
					v = -v
				}
			}
			// Cyclic/rudder must return to neutral after focus loss/reconnect.
			// An absolute lever uses the flight owner's pickup gate instead.
			raw := analogueValue(p, id, state, absolute, false)
			if changed || !focused {
				l.axisBlocked[i] = (i != 2 || mode != "absolute" && source != "slider") && math.Abs(raw) > PreviewDeadZone
			}
			if o.ReturnedFromGPS {
				l.axisBlocked[i] = l.gpsBlocked[i]
			}
			if math.Abs(raw) <= PreviewDeadZone {
				l.axisBlocked[i] = false
			}
			if !l.axisBlocked[i] {
				o.Axes[i] = int16(math.Round(v * 127))
				o.Bound[i] = true
				if i < 2 {
					pointer := v
					if o.RoleInvert[i] {
						pointer = -pointer
					}

					o.PointerAxes[i] = int16(math.Round(pointer * 127))
				}
			}
			if i == 2 {
				o.Lever = uint16(math.Round((v + 1) * 32767.5))
			}
		}
		pair := ButtonPair(p, id)
		negID, posID := directionIDs(id)
		if pair.Invert {
			negID, posID = posID, negID
		}
		n, positive := held(negID, pair.Negative), held(posID, pair.Positive)
		if pair.Invert {
			if p.AxisConvention == "native-v1" {
				o.PairInvert[i] = true
			} else {
				n, positive = positive, n
			}
		}
		o.Directions[i] = [2]bool{n, positive}
	}
	o.Absolute = mode == "absolute"
	o.Mode = mode
	o.Slider = source == "slider"
	return o
}
