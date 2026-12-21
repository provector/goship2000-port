package controllers

import "testing"

func TestSharedAxisCaptureCrossingWithoutNeutralSample(t *testing.T) {
	low := Control{Kind: "axis_travel", Index: 0, Rest: .02, Sign: -1}
	mod := Control{Kind: "button", Modifier: &low}
	p := Profile{Bindings: map[string]Binding{"flight.gear": {Kind: "control", Control: &mod}}}
	s := State{Axes: []float64{-.92}, Buttons: []bool{false}}
	c := NewCapture("flight.hover", s)
	c.GuardHeldAxes(p, 50, []float64{.02})
	s.Axes[0] = .94
	c.Update(s)
	s.Buttons[0] = true
	b, done := c.Update(s)
	if !done || b.Control.Modifier == nil || b.Control.Modifier.Sign != 1 || b.Control.Modifier.Rest != low.Rest {
		t.Fatalf("opening with Low held, crossing to High, then pressing button: done=%t binding=%+v prompt=%q", done, b, c.Prompt)
	}
	if conflicts := Conflicts(p, "flight.hover", b); len(conflicts) != 0 {
		t.Fatal(conflicts)
	}
}

func TestDirectionalSignalConflictMatrix(t *testing.T) {
	lo := Control{Kind: "axis_travel", Index: 3, Sign: -1, Rest: .01, Span: .77}
	hi := Control{Kind: "axis_travel", Index: 3, Sign: 1, Rest: .02, Span: .88}
	a := Control{Kind: "button", Index: 4}
	b := Control{Kind: "button", Index: 5}
	pair := func(m, a Control) Control { a.Modifier = &m; return a }
	for _, tc := range []struct {
		a, b     Control
		conflict bool
	}{
		{lo, hi, false}, {pair(lo, a), pair(hi, a), false}, {pair(lo, a), pair(hi, b), false},
		{pair(lo, a), pair(lo, b), false}, {pair(hi, a), pair(hi, b), false},
		{lo, pair(hi, a), false}, {hi, pair(lo, a), false}, {lo, pair(lo, a), true}, {hi, pair(hi, a), true},
		{pair(lo, a), pair(lo, a), true}, {pair(hi, a), pair(hi, a), true}, {pair(lo, a), a, false},
		{pair(hi, a), a, false}, {pair(a, lo), pair(a, hi), false},
	} {
		for _, both := range [][2]Control{{tc.a, tc.b}, {tc.b, tc.a}} {
			p := Profile{Bindings: map[string]Binding{"flight.hover": {Kind: "control", Control: &both[0]}}}
			prop := Binding{Kind: "control", Control: &both[1]}
			if got := Conflicts(p, "flight.gear", prop); (len(got) > 0) != tc.conflict {
				t.Fatalf("%v vs %v: %v", both[0], both[1], got)
			}
			if got := Conflicts(p, "orders.halt", prop); len(got) != 0 {
				t.Fatal("exclusive contexts", got)
			}
		}
	}
	for c, want := range map[Control]string{a: "Button 05", pair(a, b): "Button 05 + Button 06", lo: "Axis 04 Low", hi: "Axis 04 High", pair(lo, b): "Axis 04 Low + Button 06", pair(hi, b): "Axis 04 High + Button 06", pair(a, lo): "Button 05 + Axis 04 Low", pair(a, hi): "Button 05 + Axis 04 High"} {
		if got := c.String(); got != want {
			t.Fatalf("%q want %q", got, want)
		}
	}
	if err := pair(lo, hi).Validate(); err == nil {
		t.Fatal("opposing physical directions within one pair accepted")
	}
	p := Profile{Bindings: map[string]Binding{"flight.yaw": {Kind: "axis", Axis: 3}}}
	for _, c := range []Control{lo, hi, pair(lo, b), pair(a, hi)} {
		if len(Conflicts(p, "flight.gear", Binding{Kind: "control", Control: &c})) != 1 {
			t.Fatal("lost full-axis owner", c)
		}
	}
}

func TestKeyboardModifierCaptureAndOwnership(t *testing.T) {
	s := State{Axes: []float64{.02}, Buttons: []bool{false}, KeyboardModifiers: 1}
	c := NewCapture("flight.gear", s)
	c.Update(s)
	if c.InProgress() {
		t.Fatal("held key became first")
	}
	s.KeyboardModifiers = 0
	c.Update(s)
	s.KeyboardModifiers = 1
	c.Update(s)
	s.KeyboardModifiers = 0
	if _, done := c.Update(s); done || c.InProgress() {
		t.Fatal("keyboard-only release must retry")
	}
	s.KeyboardModifiers = 2
	c.Update(s)
	for range 400 {
		if _, done := c.Update(s); done || !c.InProgress() {
			t.Fatal("lost held key")
		}
	}
	s.Axes[0] = .85
	b, done := c.Update(s)
	if !done || b.String() != "F14 + Axis 01 High" || b.Validate(false) != nil {
		t.Fatalf("capture %v", b)
	}
	p := Profile{Bindings: map[string]Binding{"flight.hover": b}}
	if len(Conflicts(p, "flight.gear", b)) != 1 {
		t.Fatal("duplicate key modifier chord")
	}
	standalone := b.Control.action()
	if len(Conflicts(p, "flight.gear", Binding{Kind: "control", Control: &standalone})) != 0 {
		t.Fatal("standalone action blocked")
	}
	if err := b.Control.Modifier.Validate(); err == nil {
		t.Fatal("standalone key accepted")
	}
}

func TestOpposingStandaloneCaptureAndReopen(t *testing.T) {
	cfg, backend := liveFixture()
	p := cfg.Profiles[cfg.Selected]
	p.Bindings = map[string]Binding{}
	p.AxisButtons = nil
	raw := backend.s.States[p.Device.Instance]
	const rest = .03
	for _, tc := range []struct {
		id   string
		peak float64
	}{{"flight.gear", -.82}, {"flight.hover", .89}} {
		raw.Axes[0] = rest
		cap := NewCapture(tc.id, raw)
		cap.GuardHeldAxes(p, 50, []float64{rest})
		raw.Axes[0] = tc.peak
		cap.Update(raw)
		raw.Axes[0] = rest
		b, ok := cap.Update(raw)
		if !ok || len(Conflicts(p, tc.id, b)) != 0 {
			t.Fatal(tc, b)
		}
		SetBinding(&p, tc.id, b)
	}
	cfg.Profiles[p.ID] = p
	cfg.Version = RequiresVersion(cfg)
	doc, err := Load(t.TempDir() + "/" + Filename)
	if err != nil {
		t.Fatal(err)
	}
	doc.Config = cfg
	if err = doc.Save(); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	l := NewLive(doc.Config, backend)
	for _, tc := range []struct {
		x         float64
		low, high bool
	}{
		{rest, false, false}, {.04, false, false}, {-.40, true, false}, {-.38, true, false}, {-.30, false, false},
		{.91, false, true}, {-.9, true, false}, {.89, false, true}, {rest, false, false},
	} {
		raw.Axes[0] = tc.x
		got := l.Poll("flight", true)
		if got.Down["flight.gear"] != tc.low || got.Down["flight.hover"] != tc.high {
			t.Fatal(tc, got.Down)
		}
	}
}

func TestPartialAxisDirectCrossing(t *testing.T) {
	// Attach while the unassigned half is held. A direct crossing must
	// recognize the calibrated opposite half even without a neutral poll.
	for _, sign := range []int8{-1, 1} {
		known := Control{Kind: "axis_travel", Index: 0, Rest: .02, Sign: sign, Span: .83}
		p := Profile{Bindings: map[string]Binding{"flight.gear": {Kind: "control", Control: &known}}}
		s := State{Axes: []float64{-.9 * float64(sign)}, Buttons: []bool{false}}
		c := NewCapture("flight.hover", s)
		c.GuardHeldAxes(p, 50, s.Axes)
		s.Axes[0] = .9 * float64(sign)
		c.Update(s)
		s.Buttons[0] = true
		b, done := c.Update(s)
		if !done || b.Control == nil || b.Control.Modifier == nil || *b.Control.Modifier != known {
			t.Fatalf("crossing to %d lost calibrated modifier: %+v", sign, b.Control)
		}
	}
}
