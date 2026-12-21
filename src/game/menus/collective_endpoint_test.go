package menus

import (
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/flightcontrol"
	"testing"
)

func TestAbsoluteEndpointPickupBeforeRecording(t *testing.T) {
	for _, top := range []bool{true, false} {
		r := &FlightRuntime{State: &flight.State{}}
		c := &FrontEnd{Rendering: &RenderingPreview{Flight: r}}
		if top {
			r.State.Collective = 31
		}
		for i, sample := range []uint16{65535, 65312, 61356, 32768, 0, 65535} {
			if !top {
				sample = ^sample
			}
			live := flightcontrol.LiveInput{Lever: sample, Absolute: true, Epoch: 36, Mode: "absolute"}
			live.Bound[2] = true
			r.commandInput.Live = &live
			if _, _, _, err := c.filmBeginStep(flight.Timing{}, false, 0, false, nil); err != nil {
				t.Fatal(err)
			}
			input := r.collectiveOwner.Filter(r.commandInput.Live, false, r.State.Collective, &r.liveControls)
			r.State.Collective = r.liveControls.Apply(input, &r.Axes, r.State.Collective, false)
			want := int16((uint32(sample)*31 + 32767) / 65535)
			if live.Lever != sample || r.State.Collective != want || r.liveControls.Engaged != (i >= 2) {
				t.Fatalf("top=%v sample=%d got %d engaged %v, want %d", top, sample, r.State.Collective, r.liveControls.Engaged, want)
			}
		}
	}
}

func TestEndpointPickupPreservesOtherOwners(t *testing.T) {
	for _, reason := range []string{"epoch", "digital", "keyboard", "engaged", "unbound", "relative", "different target", "command", "gps", "threshold", "not at stop"} {
		r := &FlightRuntime{State: &flight.State{Collective: 31}}
		c := &FrontEnd{Rendering: &RenderingPreview{Flight: r}}
		r.liveControls = flightcontrol.LiveState{KnownLever: true, PreviousLever: 65535, PickupAnchor: 65535, Epoch: 36}
		live := flightcontrol.LiveInput{Lever: 65312, Absolute: true, Epoch: 36}
		live.Bound[2] = true
		switch reason {
		case "epoch":
			live.Epoch++
		case "digital":
			live.Digital[2][0] = true
		case "keyboard":
			r.collectiveOwner.Keyboard = true
		case "engaged":
			r.liveControls.Engaged = true
		case "unbound":
			live.Bound[2] = false
		case "relative":
			live.Absolute = false
		case "different target":
			r.State.Collective = 30
		case "gps":
			r.gpsPickup.epoch = 36
		case "threshold":
			live.Lever = 65535 - 512
		case "not at stop":
			r.liveControls.PickupAnchor = 65400
		}
		r.commandInput.Live = &live
		_, _, _, err := c.filmBeginStep(flight.Timing{}, false, 0, reason == "command", nil)
		if err != nil || r.commandInput.Live != &live {
			t.Fatalf("changed %s sample: %v", reason, err)
		}
	}
}
