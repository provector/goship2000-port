package menus

import (
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/controllers"
	gs "gunship2000-assets/game/state"
	"testing"
	"time"
)

func TestGPSAnalogueReturnRecordsStrictly(t *testing.T) {
	c := freshCompressionController(t, gs.MissionTraining, true)
	g, b := controllerDevice(c)
	latch := inputLatch{}
	frame := 0
	step := func(stick, lever float64, button Buttons) {
		t.Helper()
		raw := b.s.States[9]
		raw.Axes[0], raw.Axes[1], raw.Axes[2] = stick, stick, lever
		frame++
		button.InputTime = time.Duration(frame) * 100 * time.Millisecond
		if err := c.Handle(latch.Read(g.Merge(c, button, .1, 0, 0, false, nil))); err != nil {
			t.Fatal(err)
		}
		if err := c.AdvanceRendering(.1); err != nil {
			t.Fatal(err)
		}
	}
	z := Buttons{}
	step(0, -1, z)
	step(0, -.96, z)
	step(.48, .35, z)
	step(.48, .35, z)
	r := c.Rendering.Flight
	if !r.liveControls.Engaged {
		t.Fatal("precondition: lever did not own throttle")
	}
	prev := r.State.Collective
	step(.48, .35, Buttons{GPSOpen: true})
	step(.5, .8, z)
	step(.5, .8, Buttons{Escape: true})
	step(.5, .8, z)
	step(.5, .8, z)
	if r.State.Collective != prev {
		t.Fatal("stationary lever changed thrust", prev, r.State.Collective)
	}
	step(.52, .84, z)
	if r.Axes.X == 0 || r.Axes.Y == 0 || r.State.Collective != 29 {
		t.Fatalf("small return movement: axes=%v collective=%d", r.Axes, r.State.Collective)
	}
	c.Rendering.Initialized.EndSortieForQoL()
	if err := c.finishSortieResult(); err != nil {
		t.Fatal(err)
	}
	film, err := c.SealRecordedFilm()
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewFilmPlayback(c.Office.Assets, film, configuration.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	for !q.Done {
		if err := q.Step(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSplitPitchFreshStrictRecording(t *testing.T) {
	c := freshCompressionController(t, gs.MissionTraining, true)
	g, backend := controllerDevice(c)
	p := g.live.Config.Profiles["p"]
	delete(p.Bindings, "flight.pitch")
	p.Bindings["split.pitch_forward"] = controllers.Binding{Kind: "control", Control: &controllers.Control{Kind: "axis_travel", Index: 1, Sign: -1, Rest: 1}}
	p.Bindings["split.pitch_back"] = controllers.Binding{Kind: "control", Control: &controllers.Control{Kind: "axis_travel", Index: 3, Sign: 1, Rest: -1}}
	p.Deadzones = map[string]int{"split.pitch_forward": 0, "split.pitch_back": 0}
	g.live.Config.Profiles["p"] = p
	g.live.Config.Version = controllers.RequiresVersion(g.live.Config)
	latch := inputLatch{}
	for i, q := range [][3]float64{{1, -1, 0}, {0, -1, -64}, {1, .5, 95}, {-1, 1, 0}} {
		raw := backend.s.States[9].Axes
		raw[1], raw[3] = q[0], q[1]
		out := g.Merge(c, Buttons{InputTime: time.Duration(i+1) * 100 * time.Millisecond}, .1, 0, 0, false, nil)
		if out.Live.Axes[0] != int16(q[2]) || !out.Live.Bound[0] {
			t.Fatalf("step %d: %+v", i, out.Live)
		}
		if err := c.Handle(latch.Read(out)); err != nil {
			t.Fatal(err)
		}
		if err := c.AdvanceRendering(.1); err != nil {
			t.Fatal(err)
		}
	}
	c.Rendering.Initialized.EndSortieForQoL()
	if err := c.finishSortieResult(); err != nil {
		t.Fatal(err)
	}
	film, err := c.SealRecordedFilm()
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewFilmPlayback(c.Office.Assets, film, configuration.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	for !q.Done {
		if err := q.Step(); err != nil {
			t.Fatal(err)
		}
	}
}
