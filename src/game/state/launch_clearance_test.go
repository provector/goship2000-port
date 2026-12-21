package state

import (
	"math"
	"testing"
)

// The independent section test deliberately does not use the solver's
// clearance envelope. Keep the original expansion as a positive control.
func TestGL6bGeneratedParking(t *testing.T) {
	a := initializationAssets(t)
	conflicts, pairs, clear, closeOnly := 0, 0, 0, 0
	for _, theatre := range saveTheatres {
		for _, seed := range []int64{2, 4, 6, 10, 11, 18, 19, 21, 30, 58, 79, 103} {
			m, err := GenerateMission(a.Missions.Generation, MissionInputs{MissionType: MissionFlight, Theatre: theatre, Rank: RankCaptain, PilotName: "Initialization fixture", Seed: seed})
			if err != nil {
				t.Fatal(theatre, seed, err)
			}
			rows, flight := initializedFlight(t, a.Missions, m)
			sw, err := LaunchSwitches(m, PreflightSettings{Visibility: 1}, a.Missions.Generation.Tables.Initialization.CPGMapping)
			if err != nil {
				t.Fatal(err)
			}
			for form := range 3 {
				for j := range flight {
					flight[j].Group = 0
					if form == 1 && j < 3 || form == 2 && j >= 3 {
						flight[j].Group = 1
					}
				}
				s, err := InitializeMission(a.Missions, a.World, m, rows, flight, sw, 1234)
				if err != nil {
					t.Fatal(theatre, seed, form, err)
				}
				inside := func(p InitializedPose) bool {
					for _, b := range s.Entities[5:] {
						if (b.ModelID != 46 && b.ModelID != 88) || !b.Visible || int16(p.Height-b.Pose.Height) >= 50 {
							continue
						}
						x, z := int(p.H0)-int(b.Pose.H0), int(p.H1)-int(b.Pose.H1)
						if b.Pose.Angles[1] == 16384 || b.Pose.Angles[1] == 49152 {
							x, z = z, x
						}
						if b.ModelID == 88 {
							if x*x < 46*46 && z*z < 46*46 {
								return true
							}
							continue
						}
						if x*x < 125*125 && z*z < 200*200 {
							return true
						}
					}
					return false
				}
				// Independently trace blades around a revolution at seated
				// height. An apron or an empty corner of the bounding box is not a wall.
				strikes := func(e InitializedEntity, p InitializedPose) bool {
					g := a.World.Geometries[a.World.Models[e.ModelID]]
					tip := g.Vertices[0]
					r := math.Hypot(float64(tip[0]), float64(tip[2]))
					low := int16(0)
					for _, v := range g.Vertices {
						low = min(low, v[1])
					}
					for _, u := range s.Entities[5:] {
						if !u.Visible || (u.ModelID != 46 && u.ModelID != 88) {
							continue
						}
						dx, dz := int(p.H0)-int(u.Pose.H0), int(p.H1)-int(u.Pose.H1)
						if dx*dx+dz*dz > 500*500 {
							continue
						}
						if u.Pose.Angles[1] == 16384 || u.Pose.Angles[1] == 49152 {
							dx, dz = dz, dx
						}
						h := float64(int16(p.Height-u.Pose.Height) + tip[1] - low)
						for i := range 360 {
							sa, ca := math.Sincos(float64(i) * math.Pi / 180)
							for radius := r; radius > 0; radius -= 5 {
								x, z := math.Abs(float64(dx)+radius*sa), math.Abs(float64(dz)+radius*ca)
								if u.ModelID == 88 {
									if x < 46 && z < 46 && h < 168 {
										return true
									}
									continue
								}
								if z < 200 && h < min(300-2*x, 175-x, 125-x/3) {
									return true
								}
							}
						}
					}
					return false
				}
				rng := s.RandomState
				old := append([]InitializedEntity(nil), s.Entities[:5]...)
				changed := s.ClearLaunchHangars(a.World)
				count := 0
				for j, b := range old {
					got := s.Entities[j].Pose
					if j != s.PlayerRow && inside(b.Pose) {
						count++
						if inside(got) || strikes(b, got) || got.Height != b.Pose.Height {
							t.Fatal(theatre, seed, form, j, b.Pose, got)
						}
						for k, e := range s.Entities[:5] {
							dx, dz := int(got.H0)-int(e.Pose.H0), int(got.H1)-int(e.Pose.H1)
							if k != j && dx*dx+dz*dz < 300*300 {
								t.Fatal("reservation overlap", j, k)
							}
						}
					} else if got != b.Pose {
						t.Fatal("valid position changed", theatre, seed, form, j)
					} else if j != s.PlayerRow && strikes(b, b.Pose) {
						// Limited ramp space. A swept blade alone must never trigger relocation.
						closeOnly++
					}
				}
				if changed != (count > 0) || s.ClearLaunchHangars(a.World) || rng != s.RandomState {
					t.Fatal("unstable correction", theatre, seed, form)
				}
				conflicts += count
				if count == 2 {
					pairs++
				}
				if count == 0 {
					clear++
				}
			}
		}
	}
	if closeOnly == 0 || conflicts == 0 || pairs == 0 || clear == 0 {
		t.Fatal(conflicts, pairs, clear, closeOnly)
	}
}
