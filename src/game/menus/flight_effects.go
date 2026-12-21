package menus

import (
	"slices"

	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/sounds"
	"gunship2000-assets/game/state"
)

func soundPoint(p state.InitializedPose, speed int16) sounds.FlightPoint {
	return sounds.FlightPoint{World: [3]int32{int32(p.H0), int32(int16(p.Height)), int32(p.H1)}, Heading: p.Angles[1], Speed: int(speed)}
}

func (v *RenderingPreview) effectListener(viewer *ReplayViewer) sounds.FlightListener {
	r := v.Flight
	if r == nil || r.State == nil {
		return sounds.FlightListener{}
	}
	s := r.State
	own := sounds.FlightPoint{World: [3]int32{int32(s.Pose.H0), int32(s.Pose.Height), int32(s.Pose.H1)}, Heading: s.Pose.Angles[1], Speed: int(s.Forward)}
	l := sounds.FlightListener{FlightPoint: own, Ownship: own, Angles: s.Pose.Angles, ShaftAudible: v.flightRotorState().Powered}
	listener := flightRotorListener(v, viewer)
	external := v.ViewControls != nil && v.ViewControls.Mode > 2 || viewer != nil && !viewer.Practice && !viewer.Demo && viewer.Actor >= 0 && viewer.cameraKnown && !viewer.Map
	if external {
		l.Angles = listener.Angles
		for i, d := range listener.Offset {
			l.World[i] -= d
		}
		// In the tracker, use the observed aircraft's actual motion. A static
		// observer has no listener velocity projected into the passing source.
		l.Speed = 0
		if viewer != nil && v.Initialized != nil && viewer.Actor >= 0 && viewer.Actor < len(v.Initialized.Entities) {
			e := v.Initialized.Entities[viewer.Actor]
			l.Heading, l.Speed = e.Pose.Angles[1], int(e.RawMotion)
		}
	}
	return l
}

// Positive owners through the last generation belong to individual projectiles.
// The player bay and each short-burst emitter need stable, separate voices.
const (
	projectileGenerations = 1 << 24
	baySoundOwner         = 1 + combat.SlotCount*projectileGenerations
	firstBurstOwner       = baySoundOwner + 1
)

func (r *FlightRuntime) projectileSoundOwner(slot int) int {
	// Slot indices are recycled; the generation separates an old release tail
	// from a new occupant even if both changes arrive in one presentation.
	return 1 + slot + combat.SlotCount*int(r.projectileGeneration[slot]&(projectileGenerations-1))
}

func (v *RenderingPreview) combatOccurrence(e combat.Event) sounds.FlightOccurrence {
	r := v.Flight
	var q sounds.FlightOccurrence
	if e.Slot >= 0 && e.Slot < len(r.Combat.Slots) {
		s := r.Combat.Slots[e.Slot]
		q.Owner, q.Source = r.projectileSoundOwner(e.Slot), soundPoint(s.Pose, s.Speed)
		family := s.Flags & 3
		switch e.Kind {
		case "launch":
			if family == 3 {
				if s.Template != 0 {
					q.Action = sounds.TrackedRelease
				} else if v.Initialized != nil && e.Target != v.Initialized.PlayerRow {
					q.Action = sounds.ShortRelease
				}
			}
		case "terrain-impact", "world-exit", "hostile-impact":
			if family <= 1 || family == 3 && s.Template != 0 {
				q.Action = sounds.TrackedContact
			}
		case "sound":
			switch e.Command {
			case 7:
				if family == 2 {
					q.Action = sounds.ShortRelease
				} else if family == 1 {
					q.Action = sounds.TrackedRelease
				}
			case 8, 9:
				if family <= 1 {
					q.Action = sounds.TrackedRelease
				}
			case 0x29:
				if family == 3 && s.Template == 0 {
					q.Action = sounds.ShortRelease
				}
			case 0x10, 0x11:
				if e.SoundSubject > 0 {
					switch {
					case family == 2:
						q.Action = sounds.ShortContact
					case family == 0 || family == 1 && s.Target != 0 && int(s.Target) == e.SoundSubject-1:
						q.Action = sounds.TrackedContact
					}
				}
			}
			if q.Action == sounds.ShortRelease || q.Action == sounds.TrackedRelease {
				if v.Initialized != nil && int(s.Shooter) < len(v.Initialized.Entities) {
					shooter := v.Initialized.Entities[s.Shooter]
					q.Source = soundPoint(shooter.Pose, shooter.RawMotion)
				}
			}
		}
		if q.Action == sounds.ShortRelease {
			q.Owner = firstBurstOwner + int(s.Shooter)
		}
	}
	if e.SoundSubject > 0 && v.Initialized != nil && e.SoundSubject <= len(v.Initialized.Entities) {
		subject := v.Initialized.Entities[e.SoundSubject-1]
		q.Source = soundPoint(e.SoundPose, 0)
		if e.Slot < 0 {
			q.Action = sounds.TargetLoss
			q.Model = subject.Object.Raw[12]
		}
	}
	return q
}

func (v *RenderingPreview) bayToggleSound() sceneAudioCommand {
	q := sounds.FlightOccurrence{Action: sounds.BayToggled, Owner: baySoundOwner}
	if s := v.Flight.State; s != nil {
		q.Source.World = [3]int32{int32(s.Pose.H0), int32(s.Pose.Height), int32(s.Pose.H1)}
	}
	return sceneAudioCommand{occurrence: q}
}

// The directory observations contain only visible simulation state. Edition,
// gain, range, budgets and source arbitration belong to the sound service.
func (v *RenderingPreview) updateFlightSources(p *sounds.AudioPlayer, l sounds.FlightListener) {
	if !p.UsesFlightSources() || v.Initialized == nil || v.Flight == nil {
		return
	}
	r := v.Flight
	sources := r.effectSources[:0]
	for row, e := range v.Initialized.Entities {
		if row == v.Initialized.PlayerRow || e.Participation != 1 && e.Participation != 2 {
			continue
		}
		var kind sounds.FlightSourceKind
		switch {
		case slices.Contains(v.Initialized.FlightRows, row):
			if e.Participation != 1 || e.Kind < 0x21 || e.Kind > 0x26 {
				continue
			}
			kind = sounds.FormationAircraft
		case e.Kind == 0:
			kind = sounds.OtherHelicopter
		case e.Kind == 1:
			kind = sounds.OtherAircraft
		default:
			continue
		}
		sources = append(sources, sounds.FlightSource{Point: soundPoint(e.Pose, e.RawMotion), Kind: kind, Owner: -2 - row, Descending: e.Participation == 2})
	}
	var live [combat.SlotCount]int
	if r.Combat != nil {
		for slot, s := range r.Combat.Slots {
			if s.Lifetime == 0 {
				continue
			}
			live[slot] = r.projectileSoundOwner(slot)
			if (s.Flags&3 == 0 || s.Flags&3 == 1) && s.Lifetime > 126 || s.Flags&3 == 2 || s.Flags&3 == 3 && s.Template == 0 {
				continue
			}
			sources = append(sources, sounds.FlightSource{Point: soundPoint(s.Pose, s.Speed), Kind: sounds.TrackedInFlight, Owner: live[slot]})
		}
	}
	r.effectSources = sources
	p.UpdateFlightSources(l, sources, live[:])
}
