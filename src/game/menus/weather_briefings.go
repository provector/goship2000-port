//go:build devtools

package menus

import (
	"fmt"
	gs "gunship2000-assets/game/state"
)

// Every pair starts with the same generator, pilot, rank, loadout and
// environment. The two Intel phrases share the same historical category.
func briefingFlights(flights map[string]suppliedFlight) {
	// Normal briefing and mission clock. No weather or visibility override.
	for _, route := range []struct {
		name, base string
		seed       int64
		aircraft   int
	}{
		{"natural-aurora", "gl2-ANTC3", 21, 0},
		{"hangar", "gl2-ANTC3", 19, 0},
		{"hangar-gulf", "gl2-GULF5", 2, 1},
		{"hangar-phil", "gl2-PHIL1", 19, 2},
		{"hangar-euro", "gl2-EURO7", 30, 5},
		{"landed", "gl2-EURO7", 1, 2},
		{"instruments", "gl2-EURO7", 1, 1},
	} {
		f := flights[route.base]
		if route.name == "hangar-gulf" {
			f.profile.mission = gs.MissionFlight
		}
		f.profile.seed = route.seed
		f.profile.aircraft = route.aircraft
		f.start = nil
		f.prepare = func(c *FrontEnd) error { c.Mission.Settings.Visibility = 1; return nil }
		flights["gl6-"+route.name] = f
	}
	for _, r := range []struct {
		id, world string
		seed      int64
		effect    string
	}{
		{"01", "EURO7", 24, "Rain"}, {"02", "EURO7", 24, "Snow"}, {"03", "EURO7", 24, "Fog"},
		{"04", "GULF5", 269, "Sandstorm"}, {"05", "GULF5", 209, "Fog"},
		{"06", "PHIL1", 111, "Rain"}, {"07", "PHIL1", 97, "Storm"}, {"08", "PHIL1", 379, "Fog"}, {"09", "PHIL1", 379, "Fog+Rain"},
		{"10", "ANTC3", 90, "Snow"}, {"11", "ANTC3", 44, "Blizzard"}, {"12", "ANTC3", 21, "Aurora"},
		{"13", "EURO7", 1, ""}, {"14", "GULF5", 20, ""}, {"15", "PHIL1", 6, ""}, {"16", "ANTC3", 14, ""},
	} {
		profiles := [2]string{"poor", "limited"}
		if r.effect == "" {
			profiles = [2]string{"good", "excellent"}
		}
		for draw, desc := range profiles {
			f := flights["gl2-"+r.world]
			f.profile.seed = r.seed
			f.start = nil
			f.prepare = func(c *FrontEnd) error {
				s := c.Mission
				if got := s.Data.SourceWorld.TerrainName; got != r.world {
					return fmt.Errorf("briefing %s expected %s, got %s", r.id, r.world, got)
				}
				s.Settings.Visibility = 1
				v := s.View
				m := s.Data
				q := &m.Conditions
				before := *q
				if r.effect == "" {
					q.Flags &^= 0x300
					q.Hour = 12
				} else {
					q.Flags |= 256
				}
				switch r.id {
				case "02":
					q.Temperature = 26
				case "03":
					q.Temperature = 36
					q.WindSpeed = 0
				case "12":
					q.Hour = 22
					q.Flags |= 512
				}
				v.intel.category = q.Flags & 256
				v.intel.resolved, v.intel.draw = true, draw
				cl := missionClimate(m, q.Flags, v.intel.description(q.Flags))
				fmt.Printf("BRIEF %s %s seed=%d before=%04x after=%04x hour=%d wind=%.3f km/h temp=%.2f C automatic=%s\n", r.id, desc, r.seed, before.Flags, q.Flags, q.Hour, cl.windKmh, cl.temperatureC, cl.possible())
				switch r.effect {
				case "", "Fog":
					return nil
				case "Fog+Rain":
					v.forecastDemo = "Fog"
				default:
					v.forecastDemo = r.effect
				}
				v.showcase = func(c climate, phase uint64) artisticLayer {
					effect := r.effect
					if effect == "Aurora" {
						return artisticLayer{effect: effect, weight: 1, fall: 1}
					}
					// A recording window on the mission clock only. The original
					// scatter and polar palette are still published by the game.
					const begin, end = 122, 976
					weight := float32(0)
					if phase > begin && phase < end {
						weight = easeWeather(min(phase-begin, end-phase), weatherFade)
					}
					fog := effect == "Fog+Rain"
					if weight == 0 {
						if fog {
							return artisticLayer{effect: "Fog", weight: 1, fall: 1}
						}
						return artisticLayer{}
					}
					if fog {
						effect = "Rain"
					}
					return artisticLayer{effect: effect, weight: weight, underFog: fog, fall: fallRate(effect, c.windKmh), cool: c.region == "EURO" && effect == "Snow"}
				}
				return nil
			}
			flights["weather-"+r.id+"-"+desc] = f
		}
	}
}
