package menus

import (
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/sounds"
	"gunship2000-assets/game/state"
	"testing"
)

func TestFlightAudioBatchedContactAndLossObservations(t *testing.T) {
	v := &RenderingPreview{Flight: &FlightRuntime{Combat: &combat.State{}, State: &flight.State{}}, Initialized: &state.InitializedMission{Entities: make([]state.InitializedEntity, 4)}}
	r := v.Flight
	r.Combat.Slots[0] = combat.Projectile{Flags: 1, Target: 2}
	v.Initialized.Entities[2].Object.Raw[12] = 46
	r.Combat.Events = []combat.Event{
		{Kind: "launch", Slot: 0}, {Kind: "sound", Command: 7, Slot: 0}, {Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 3}, {Kind: "impact", Slot: 0, Target: 2}, {Kind: "sound", Command: 0x10, Slot: -1, SoundSubject: 3}, {Kind: "terrain-impact", Slot: 0},
	}
	v.collectCombatEvents()
	r.Combat.Slots[0] = combat.Projectile{Flags: 2}
	r.Combat.Events = []combat.Event{{Kind: "launch", Slot: 0}, {Kind: "sound", Command: 7, Slot: 0}, {Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 2}}
	v.collectCombatEvents()
	q := v.takeSceneAudio()
	want := []sounds.FlightAction{sounds.TrackedRelease, sounds.TrackedContact, sounds.TargetLoss, sounds.ShortRelease, sounds.ShortContact}
	if len(q) != len(want) {
		t.Fatal(q)
	}
	for i, a := range want {
		if q[i].occurrence.Action != a {
			t.Fatal(i, q[i])
		}
	}
	if q[0].occurrence.Owner == q[3].occurrence.Owner || q[2].occurrence.Model != 46 {
		t.Fatal(q)
	}
	for _, e := range r.CombatEvents {
		if e.SoundSubject != 0 {
			t.Fatal("observation retained in diagnostic state")
		}
	}
	r.SystemFlags = 0
	v.applyFlightCommand(9, nil)
	if len(v.takeSceneAudio()) != 0 {
		t.Fatal("unavailable bay")
	}
	r.SystemFlags = 1
	v.applyFlightCommand(9, nil)
	if got := v.takeSceneAudio(); len(got) != 1 || got[0].occurrence.Action != sounds.BayToggled || got[0].event != 0 {
		t.Fatal(got)
	}
}

func TestFlightSpatialObservationsSurviveBatch(t *testing.T) {
	v := &RenderingPreview{Flight: &FlightRuntime{Combat: &combat.State{}}, Initialized: &state.InitializedMission{Entities: make([]state.InitializedEntity, 3)}}
	contact := state.InitializedPose{H0: 5000, Height: 23, H1: 140}
	target := state.InitializedPose{H0: 5200, H1: 110}
	r := v.Flight
	r.Combat.Slots[0] = combat.Projectile{Flags: 1, Target: 2, Pose: target}
	v.Initialized.Entities[2].Object.Raw[12] = 46
	r.Combat.Events = []combat.Event{
		{Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 3, SoundPose: contact},
		{Kind: "sound", Command: 0x10, Slot: -1, SoundSubject: 3, SoundPose: target},
		{Kind: "wreckmodel-ready", Target: 2, SoundSubject: 3, Pose: target},
		{Kind: "wreckmodel-ready", Target: 1, Pose: contact}, // Unrelated replacement.
	}
	v.collectCombatEvents()
	q := v.takeSceneAudio()
	if len(q) != 3 {
		t.Fatal(q)
	}
	for i, want := range []sounds.FlightAction{sounds.TrackedContact, sounds.TargetLoss, sounds.AircraftWreck} {
		if q[i].occurrence.Action != want {
			t.Fatal(i, q)
		}
	}
	if q[0].occurrence.Source != soundPoint(contact, 0) || q[1].occurrence.Source != soundPoint(target, 0) || q[2].occurrence.Source != soundPoint(target, 0) || q[2].event != 0 {
		t.Fatal(q)
	}
	for _, e := range r.CombatEvents {
		if e.SoundSubject != 0 || e.SoundPose != (state.InitializedPose{}) {
			t.Fatal(e)
		}
	}
	v.collectCombatEvents()
	if len(v.takeSceneAudio()) != 0 || len(r.CombatEvents) != 4 {
		t.Fatal("repeat or history change")
	}
}

func TestAmigaBurstOwners(t *testing.T) {
	v := &RenderingPreview{Flight: &FlightRuntime{Combat: &combat.State{}}, Initialized: &state.InitializedMission{Entities: make([]state.InitializedEntity, 4)}}
	r := v.Flight
	release := func(slot int, shooter byte, flags uint16, cue uint16) int {
		r.Combat.Slots[slot] = combat.Projectile{Flags: flags, Shooter: shooter}
		r.projectileGeneration[slot]++
		e := combat.Event{Kind: "sound", Slot: slot, Command: cue}
		if cue == 0 {
			e.Kind = "launch"
			e.Target = 1
		}
		return v.combatOccurrence(e).Owner
	}
	first := release(0, 0, 2, 7)
	if first == 0 || release(1, 0, 2, 7) != first || release(0, 0, 2, 7) != first {
		t.Fatal("one emitter split across slots or generations")
	}
	other := release(2, 1, 3, 0x29)
	if other == first || other == 0 || release(3, 1, 3, 0) != other {
		t.Fatal("independent emitter lost or split")
	}
	a, b := release(0, 0, 1, 7), release(0, 0, 1, 7)
	bay := v.bayToggleSound().occurrence.Owner
	if bay == 0 || a == b || a == first || b == first || bay == first || bay == other || bay == a || bay == b {
		t.Fatal(first, other, a, b, bay)
	}
}
