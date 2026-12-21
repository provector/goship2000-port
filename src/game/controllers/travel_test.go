package controllers

import (
	"math"
	"path/filepath"
	"slices"
	"testing"
)

func capturedTravel(t *testing.T, id string, axis int, rest, pressed float64) Binding {
	t.Helper()
	s := State{Axes: make([]float64, axis+1)}
	s.Axes[axis] = rest
	c := NewCapture(id, s)
	if _, done := c.Update(s); done {
		t.Fatal("captured resting input")
	}
	s.Axes[axis] += .01 * (pressed - rest)
	if _, done := c.Update(s); done {
		t.Fatal("captured noise")
	}
	s.Axes[axis] = pressed
	b, done := c.Update(s)
	if !done {
		s.Axes[axis] = rest
		b, done = c.Update(s)
	}
	if !done || b.Control == nil || b.Control.Kind != "axis_travel" || b.Control.Rest != rest {
		t.Fatalf("capture %s: %+v", id, b)
	}
	return b
}

func TestDirectionalAxisThresholdAndRearm(t *testing.T) {
	for _, values := range [][2]float64{{-1, 1}, {0, 1}, {0, -1}, {1, -1}, {1, 0}, {-1, 0}, {-.72, .99}} {
		c, backend := liveFixture()
		b := capturedTravel(t, "menu.selector1", 3, values[0], values[1])
		p := c.Profiles[c.Selected]
		SetBinding(&p, "menu.selector1", b)
		c.Profiles[p.ID] = p
		c.Version = RequiresVersion(c)
		doc, _ := Load(filepath.Join(t.TempDir(), Filename))
		doc.Config = c
		if err := doc.Save(); err != nil {
			t.Fatal(err)
		}
		doc, err := Load(doc.Path)
		if err != nil {
			t.Fatal(err)
		}
		l := NewLive(doc.Config, backend)
		raw := backend.s.States[42].Axes
		check := func(frac float64, ctx string, focus, want bool) {
			t.Helper()
			end := values[1]
			raw[3] = b.Control.Rest + frac*(end-b.Control.Rest)
			if got := l.Poll(ctx, focus).Down["menu.selector1"]; got != want {
				t.Fatalf("rest %v travel %v %s: got %v want %v", values[0], frac, ctx, got, want)
			}
		}
		check(0, "office", true, false)
		check(.49, "office", true, false)
		check(.50, "office", true, true)
		check(.48, "office", true, true)
		check(.45, "office", true, false)
		check(.7, "office", true, true)
		check(.7, "flight", true, false)
		check(.49, "flight", true, false)
		check(.44, "flight", true, false)
		check(.51, "flight", true, true)
		check(.48, "flight", false, false)
		check(.7, "flight", true, false)
		check(.4, "flight", true, false)
		l.Config.AxisButtonThreshold = 95
		check(.94, "flight", true, false)
		check(.95, "flight", true, true)
		check(.9, "flight", true, false)
		d := backend.s.Devices
		backend.s.Devices = nil
		l.Poll("flight", true)
		backend.s.Devices = d
		check(1, "flight", true, false)
		check(0, "flight", true, false)
		check(1, "flight", true, true)
	}
}

func TestSplitFlightAxesAndCollectiveTravel(t *testing.T) {
	for role, id := range Basic[:4] {
		c, backend := liveFixture()
		p := c.Profiles[c.Selected]
		p.AxisConvention = "native-v1"
		p.CollectiveMode = ""
		p.CollectiveSource = "slider"
		p.Bindings = map[string]Binding{}
		p.AxisButtons = nil
		keys := splitPairs[id]
		p.Deadzones = map[string]int{keys[0]: 0, keys[1]: 0}
		left := capturedTravel(t, keys[0], 0, -1, 1)
		right := capturedTravel(t, keys[1], 1, 1, -1)
		SetBinding(&p, keys[0], left)
		s := State{Axes: []float64{0, 1}}
		if got := AxisValue(p, id, s, false); got != -.5 {
			t.Fatal("one side", id, got)
		}
		SetBinding(&p, keys[1], right)
		c.Profiles[p.ID] = p
		c.Version = RequiresVersion(c)
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
		l := NewLive(c, backend)
		raw := backend.s.States[42].Axes
		for _, q := range [][3]float64{{0, 0, 0}, {.5, 0, -.5}, {0, .75, .75}, {1, 1, 0}, {.25, 1, .75}, {0, 0, 0}} {
			raw[0], raw[1] = 2*q[0]-1, 1-2*q[1]
			out := l.PollFlight("flight", true, false)
			if !out.Bound[role] || out.Axes[role] != int16(math.Round(q[2]*127)) || AxisValue(p, id, backend.s.States[42], false) != q[2] {
				t.Fatalf("%s %v: %+v", id, q, out)
			}
			if role == 2 && (out.Slider || out.Mode != "relative_height" || out.Lever != uint16(math.Round((1+q[2])*32767.5))) {
				t.Fatal(out)
			}
		}
		if role == 2 {
			for _, q := range [][3]float64{{-1, 1, 32768}, {1, 1, 0}, {-1, -1, 65535}} {
				raw[0], raw[1] = q[0], q[1]
				out := l.PollFlight("flight", true, true)
				if !out.Absolute || out.Lever != uint16(q[2]) {
					t.Fatal(q, out)
				}
			}
		}
		raw[0], raw[1] = 0, 1
		l.PollFlight("flight", true, false)
		l.PollFlightGPS("map", true, false, GPSEnter)
		raw[0] = .05
		if out := l.PollFlightGPS("flight", true, false, GPSLeave); !out.ReturnedFromGPS || !out.Bound[role] || out.Axes[role] != -67 {
			t.Fatal("GPS", id, out)
		}
	}
}

func TestAxisDeadzoneTransferAndNeutralProtection(t *testing.T) {
	c, b := liveFixture()
	p := c.Profiles[c.Selected]
	p.Bindings["flight.pitch"] = Binding{Kind: "axis", Axis: 0}
	s := b.s.States[42]
	s.Axes[0] = .51
	if AxisValue(p, "flight.pitch", s, false) != .51 {
		t.Fatal("legacy transfer changed")
	}
	p.Deadzones = NewDeadzones()
	p.Deadzones["flight.pitch"] = 50
	p.Deadzones["flight.roll"] = 0
	c.Profiles[p.ID] = p
	c.Version = RequiresVersion(c)
	l := NewLive(c, b)
	s.Axes[0] = .45
	if out := l.Poll("flight", true); out.Bound[0] {
		t.Fatal("configured deadzone bypassed neutral protection")
	}
	s.Axes[0] = 0
	l.Poll("flight", true)
	s.Axes[0] = .5
	s.Axes[1] = .04
	if out := l.Poll("flight", true); out.Axes[0] != 0 || out.Axes[1] != 5 {
		t.Fatal(out)
	}
	for _, q := range [][2]float64{{.51, .02}, {.75, .5}, {1, 1}, {-1, -1}} {
		s.Axes[0] = q[0]
		if v := AxisValue(p, "flight.pitch", s, false); math.Abs(v-q[1]) > 1e-8 || l.Poll("flight", true).Axes[0] != int16(math.Round(q[1]*127)) {
			t.Fatal(q, v)
		}
	}
	p.Deadzones["flight.collective"] = 20
	for _, src := range []string{"slider", "centered"} {
		p.CollectiveSource = src
		s.Axes[2] = .04
		v := AxisValue(p, "flight.collective", s, true)
		if src == "slider" && math.Abs(v-.05) > 1e-9 || src == "centered" && v != 0 {
			t.Fatal(src, v)
		}
	}
}

func TestSplitConflictsByRoleAndMovement(t *testing.T) {
	c, _ := liveFixture()
	p := c.Profiles[c.Selected]
	half := capturedTravel(t, "split.yaw_left", 0, 0, -1)
	if found := Conflicts(p, "split.yaw_left", half); !slices.Contains(found, "flight.yaw") || !slices.Contains(found, "flight.pitch") {
		t.Fatal(found)
	}
	p.Bindings = map[string]Binding{}
	p.AxisButtons = nil
	SetBinding(&p, "split.yaw_left", half)
	opposite := capturedTravel(t, "split.yaw_right", 0, 0, 1)
	if found := Conflicts(p, "split.yaw_right", opposite); len(found) != 0 {
		t.Fatal(found)
	}
	for _, id := range []string{"split.roll_left", "weapon.chaff", "flight.roll_left"} {
		if found := Conflicts(p, id, half); !slices.Equal(found, []string{"split.yaw_left"}) {
			t.Fatal(id, found)
		}
	}
	if found := Conflicts(p, "gps.scale", half); len(found) != 0 {
		t.Fatal(found)
	}
	if found := Conflicts(p, "flight.yaw", Binding{Kind: "axis", Axis: 3}); !slices.Equal(found, []string{"split.yaw_left"}) {
		t.Fatal(found)
	}
}
