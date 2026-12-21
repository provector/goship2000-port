package controllers

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDigitalCaptureWaitsForRelease(t *testing.T) {
	s := State{Buttons: make([]bool, 2)}
	capture := NewCapture("flight.gear", s)
	s.Buttons[0] = true
	for range 600 {
		if _, done := capture.Update(s); done {
			t.Fatal("held single prematurely accepted")
		}
	}
	s.Buttons[0] = false
	b, done := capture.Update(s)
	if !done || b.String() != "Button 01" {
		t.Fatal(b, done)
	}
}

func TestOrderedCapture(t *testing.T) {
	s := State{Buttons: make([]bool, 2)}
	capture := NewCapture("flight.gear", s)
	s.Buttons[1] = true
	capture.Update(s)
	s.Buttons[0] = true
	b, done := capture.Update(s)
	if !done || b.String() != "Button 02 + Button 01" {
		t.Fatal(b, done)
	}
}

func TestCombinationConflictMatrix(t *testing.T) {
	lb := Control{Kind: "button", Index: 4}
	rb := Control{Kind: "button", Index: 5}
	a := Control{Kind: "button", Index: 0}
	b := Control{Kind: "hat", Index: 0, Direction: 2}
	lt := Control{Kind: "axis_travel", Index: 1, Rest: -1, Sign: 1}
	rt := Control{Kind: "axis_travel", Index: 2, Rest: 1, Sign: -1}
	pair := func(mod, action Control) Control { action.Modifier = &mod; return action }
	for _, tc := range []struct {
		name          string
		first, second Control
		reject        bool
	}{
		{"standalone modifier", lb, pair(lb, a), true}, {"shared modifier", pair(lb, a), pair(lb, b), false},
		{"shared action", pair(lb, a), pair(rb, a), false}, {"standalone action", pair(lb, a), a, false},
		{"duplicate", pair(lb, a), pair(lb, a), true}, {"trigger modifier", lt, pair(lt, a), true},
		{"trigger action", pair(lb, rt), rt, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, order := range [][2]Control{{tc.first, tc.second}, {tc.second, tc.first}} {
				p := testConfig().Profiles["profile"]
				SetBinding(&p, "flight.gear", Binding{Kind: "control", Control: &order[0]})
				test := Binding{Kind: "control", Control: &order[1]}
				got := Conflicts(p, "flight.hover", test)
				if (len(got) > 0) != tc.reject {
					t.Fatal(order, got)
				}
				if got := Conflicts(p, "orders.halt", test); len(got) > 0 {
					t.Fatal("cross-context", got)
				}
			}
		})
	}
	p := testConfig().Profiles["profile"]
	for id, x := range map[string]Control{"flight.gear": pair(lb, a), "flight.hover": pair(lb, b)} {
		SetBinding(&p, id, Binding{Kind: "control", Control: &x})
	}
	single := Binding{Kind: "control", Control: &lb}
	for i, id := range []string{"flight.gear", "flight.hover", ""} {
		if got := Conflicts(p, "flight.rotor", single); len(got) != 2-i {
			t.Fatal(got)
		}
		SetBinding(&p, id, Binding{})
	}
}

func TestCombinationProfileRoundtrip(t *testing.T) {
	cfg := testConfig()
	p := cfg.Profiles[cfg.Selected]
	control := Control{Kind: "axis_travel", Sign: -1, Rest: 1, Index: 0, Modifier: &Control{Kind: "hat", Index: 0, Direction: 4}}
	b := Binding{Kind: "control", Control: &control}
	SetBinding(&p, "flight.gear", b)
	doc, err := Load(filepath.Join(t.TempDir(), Filename))
	if err != nil {
		t.Fatal(err)
	}
	doc.Config = cfg
	if err = doc.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Config.Profiles[p.ID].Bindings["flight.gear"]; !reflect.DeepEqual(got, b) {
		t.Fatal(got)
	}
	for _, m := range []Control{control, control.action(), {Kind: "button", Index: 999}, {Kind: "invalid"}} {
		bad := control
		bad.Modifier = &m
		p.Bindings["flight.hover"] = Binding{Kind: "control", Control: &bad}
		if err := cfg.Validate(); err == nil {
			t.Fatal("invalid combination accepted", m)
		}
	}
	p.Bindings["flight.hover"] = b
	if err := cfg.Validate(); err == nil {
		t.Fatal("duplicate combination accepted")
	}
	SetBinding(&p, "flight.hover", Binding{})
	SetBinding(&p, "flight.gear", Binding{})
	doc.Config = cfg
	if err = doc.Save(); err != nil {
		t.Fatal(err)
	}
	again, err = Load(doc.Path)
	if err != nil || len(again.Config.Profiles[p.ID].Bindings) != 0 {
		t.Fatal("clear", err)
	}
}

func TestCombinationTriggerHysteresisAndLifecycle(t *testing.T) {
	cfg, backend := liveFixture()
	p := cfg.Profiles[cfg.Selected]
	p.Bindings = map[string]Binding{}
	p.AxisButtons = nil
	mod := Control{Kind: "axis_travel", Index: 0, Rest: -1, Sign: 1}
	action := Control{Kind: "button", Index: 1, Modifier: &mod}
	SetBinding(&p, "flight.gear", Binding{Kind: "control", Control: &action})
	single := action.action()
	SetBinding(&p, "flight.hover", Binding{Kind: "control", Control: &single})
	cfg.Profiles[p.ID] = p
	cfg.Version = 6
	l := NewLive(cfg, backend)
	raw := backend.s.States[42]
	poll := func(epoch string, focus bool, axis float64, button bool, pair, single bool) {
		raw.Axes[0], raw.Buttons[1] = axis, button
		got := l.Poll(epoch, focus)
		if got.Down["flight.gear"] != pair || got.Down["flight.hover"] != single {
			t.Fatalf("%s %v %v %v -> %+v", epoch, focus, axis, button, got.Down)
		}
	}
	poll("f", true, -1, false, false, false)
	poll("f", true, 0, false, false, false)
	poll("f", true, -.04, true, true, false)
	poll("f", true, -.10, true, false, false)
	poll("f", true, .1, true, false, false)
	poll("f", true, 0, false, false, false)
	poll("f", true, 0, true, true, false)
	poll("gps", true, 0, true, false, false)
	poll("gps", false, 0, true, false, false)
	poll("f", true, 0, true, false, false)
	poll("f", true, -1, false, false, false)
	poll("f", true, -1, true, false, true)
	backend.s.Devices = nil
	poll("f", true, 0, true, false, false)
	backend.s.Devices = []Device{p.Device}
	poll("f", true, 0, true, false, false)
}

func TestCaptureOpenedWithBoundTriggerHeld(t *testing.T) {
	s := State{Axes: []float64{1}, Buttons: []bool{true, false}}
	p := Profile{Bindings: map[string]Binding{"flight.gear": {Kind: "control", Control: &Control{Kind: "axis_travel", Index: 0, Rest: -1, Sign: 1}}}}
	c := NewCapture("flight.hover", s)
	c.GuardHeldAxes(p, 50, nil)
	s.Buttons[0] = false
	s.Axes[0] = -1
	c.Update(s)
	s.Buttons[1] = true
	c.Update(s)
	s.Axes[0] = .2
	b, done := c.Update(s)
	if !done || b.Control.Modifier == nil || b.Control.Modifier.Index != 1 || b.Control.Rest != -1 || b.Control.Span != 0 {
		t.Fatal(b, done)
	}
	for range 4 {
		s.Buttons[0] = true
		again, _ := c.Update(s)
		if !reflect.DeepEqual(b, again) {
			t.Fatal("resolved capture changed")
		}
	}
}

func TestCombinationSamePollCaptureRetriesFreshly(t *testing.T) {
	s := State{Buttons: make([]bool, 3)}
	c := NewCapture("flight.hover", s)
	s.Buttons[0], s.Buttons[1] = true, true
	c.Update(s)
	s.Buttons[0], s.Buttons[1] = false, false
	if _, done := c.Update(s); done {
		t.Fatal("invented press order")
	}
	s.Buttons[2] = true
	c.Update(s)
	s.Buttons[2] = false
	b, done := c.Update(s)
	if !done || b.String() != "Button 03" {
		t.Fatal(b, done)
	}
}

func TestTriggerStrokeCannotChangeOwnerBetweenThresholds(t *testing.T) {
	cfg, backend := liveFixture()
	p := cfg.Profiles[cfg.Selected]
	single := Control{Kind: "axis_travel", Index: 0, Sign: 1}
	pair := Control{Kind: "axis_endpoint", Index: 0, Sign: 1, Modifier: &Control{Kind: "button", Index: 4}}
	p.Bindings = map[string]Binding{"flight.hover": {Kind: "control", Control: &single}, "flight.gear": {Kind: "control", Control: &pair}}
	p.AxisButtons = nil
	cfg.Profiles[p.ID] = p
	l := NewLive(cfg, backend)
	raw := backend.s.States[42]
	read := func(v float64, single, chord bool) {
		raw.Axes[0] = v
		out := l.Poll("flight", true)
		if out.Down["flight.hover"] != single || out.Down["flight.gear"] != chord {
			t.Fatal(v, out.Down)
		}
	}
	read(0, false, false)
	raw.Buttons[4] = true
	read(0, false, false)
	read(.65, true, false)
	read(1, true, false)
	read(0, false, false)
	read(1, false, true)
	read(.6, false, false)
	read(.98, false, false)
	read(0, false, false)
}

func TestUnknownTriggerHeldAtCaptureOpening(t *testing.T) {
	s := State{Axes: []float64{1}, Buttons: []bool{false}}
	c := NewCapture("flight.gear", s)
	c.GuardHeldAxes(Profile{}, 50, []float64{-1})
	s.Axes[0] = -1
	c.Update(s)
	s.Buttons[0] = true
	if _, done := c.Update(s); done {
		t.Fatal("opening trigger release became modifier")
	}
	s.Buttons[0] = false
	b, done := c.Update(s)
	if !done || b.String() != "Button 01" {
		t.Fatal(b, done)
	}
}

func TestCombinationProfileSwitchRearms(t *testing.T) {
	cfg, backend := liveFixture()
	p := cfg.Profiles[cfg.Selected]
	b := Control{Kind: "button", Index: 0, Modifier: &Control{Kind: "button", Index: 4}}
	p.Bindings = map[string]Binding{"flight.hover": {Kind: "control", Control: &b}}
	p.AxisButtons = nil
	cfg.Profiles[p.ID] = p
	second := p
	second.ID = "other"
	second.Device.Serial = "different"
	second.Bindings = map[string]Binding{"flight.gear": {Kind: "control", Control: &b}}
	cfg.Profiles[second.ID] = second
	l := NewLive(cfg, backend)
	raw := backend.s.States[42]
	l.Poll("flight", true)
	raw.Buttons[4] = true
	l.Poll("flight", true)
	raw.Buttons[0] = true
	if !l.Poll("flight", true).Down["flight.hover"] {
		t.Fatal("first profile")
	}
	l.Config.Selected = second.ID
	backend.s.Devices = []Device{second.Device}
	if got := l.Poll("flight", true); got.Down["flight.hover"] || got.Down["flight.gear"] {
		t.Fatal("held through profile switch")
	}
	raw.Buttons[4], raw.Buttons[0] = false, false
	l.Poll("flight", true)
	raw.Buttons[4] = true
	l.Poll("flight", true)
	raw.Buttons[0] = true
	if got := l.Poll("flight", true); got.Down["flight.hover"] || !got.Down["flight.gear"] {
		t.Fatal("second profile")
	}
}
