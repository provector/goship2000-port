package menus

import (
	"fmt"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/atmosphere"
	"testing"
)

func TestGeneratedWeatherOutcomes(t *testing.T) {
	// Columns are dry (including reduced-only), rain, storm, snow, blizzard,
	// fog, fog with rain and sandstorm. Rows are Excellent through Poor.
	for world, want := range map[string][4][8]int{
		"EURO": {{25}, {35}, {0, 16, 0, 5, 0, 4}, {0, 7, 0, 4, 0, 4}},
		"GULF": {{45}, {30}, {15, 0, 0, 0, 0, 2}, {1, 0, 0, 0, 0, 2, 0, 5}},
		"PHIL": {{20}, {35}, {0, 18, 5, 0, 0, 2, 3}, {0, 6, 8, 0, 0, 1, 2}},
		"ANTC": {{15}, {35}, {4, 0, 0, 21, 5}, {1, 0, 0, 9, 10}},
	} {
		var got [4][8]int
		for i := range 100 {
			o := weatherOutcome(world, i)
			for j, e := range []string{"", "Rain", "Storm", "Snow", "Blizzard", "Fog", "Fog+Rain", "Sandstorm"} {
				if o.effect == e {
					got[o.visibility-1][j]++
				}
			}
		}
		if got != want || weatherOutcome(world, 100).visibility != 0 {
			t.Fatalf("%s joint outcomes %v", world, got)
		}
		m := &state.MissionData{World: world + "1.WRL"}
		m.Inputs.MissionType = state.MissionSingle
		for i := range 2000 {
			m.ObjectHash = fmt.Sprint(i)
			m.Conditions.Flags = uint16(i&3) << 8
			f := generatedWeather(m)
			if f.visibility == 0 || generatedWeather(m) != f {
				t.Fatal("unstable profile", i)
			}
			night := m.Conditions.Flags&512 != 0
			if (f.effect == "Aurora") != (world == "ANTC" && night && !f.reduced() && auroraSelected(m)) {
				t.Fatal("aurora", i, f)
			}
			z, w := f.temperatureC, float64(f.windKnots)*1.852
			ok := true
			switch f.effect {
			case "Rain":
				ok = z > 0 && (world != "PHIL" || w < 30)
			case "Snow":
				ok = z <= 0 && (world != "ANTC" || w < 30)
			case "Blizzard":
				ok = z <= 0 && w >= 30
			case "Storm":
				ok = w >= 30
			case "Sandstorm":
				ok = w >= 30 && f.visibility == render3d.Poor
			case "Fog", "Fog+Rain":
				ok = w < 20 && (world == "PHIL" && z <= 30 || world == "GULF" && z <= 22 || world == "EURO" && z >= 0 && z <= 4 && w == 0)
			}
			if !ok {
				t.Fatal(world, i, f)
			}
		}
		m.Inputs.MissionType = state.MissionSimulated
		if generatedWeather(m).visibility != 0 {
			t.Fatal("authored override")
		}
	}
}

func TestGeneratedWeatherSignalIsolation(t *testing.T) {
	for _, tc := range []struct{ world, selected, want string }{
		{"PHIL", "Rain", "Rain"}, {"PHIL", "Storm", "Storm"}, {"PHIL", "Fog+Rain", "Rain"}, {"ANTC", "Snow", "Snow"}, {"ANTC", "Blizzard", "Blizzard"},
	} {
		m := &state.MissionData{World: tc.world}
		e := &render3d.EnvironmentState{Prefix: tc.world, RNG: 8}
		p := RenderingPreview{Flight: &FlightRuntime{}, Initialized: &state.InitializedMission{}, modernAir: true}
		p.Scene.Environment = e
		p.setWeatherProfile(weatherProfile{render3d.Poor, tc.selected, 0, 12})
		w := atmosphere.ModernWeather()
		if p.weatherClock == nil || p.glVisibility(w.Mode) != render3d.Poor || p.glVisibility("Original") != 0 {
			t.Fatal("visibility or clock", tc)
		}
		if l := p.weatherLayer(m, w, e); (tc.selected == "Fog+Rain") != (l.effect == "Fog") {
			t.Fatal("start", l)
		}
		for i := 512; i <= 640; i++ {
			p.weatherClock.StepFlight(16, true, uint16(i))
		}
		for _, mode := range []string{"Enhanced", "Combined", "Original"} {
			w.Mode = mode
			l := p.weatherLayer(m, w, e)
			if mode == "Original" {
				if l.effect != "" {
					t.Fatal(l)
				}
			} else if l.effect != tc.want || l.weight < .95 || l.underFog != (tc.selected == "Fog+Rain") {
				t.Fatal("lost selected event", tc, l)
			}
		}
		if e.RNG != 8 || e.Phase != 0 || e.Switches != 0 {
			t.Fatal("native state modified")
		}
		native := p.weatherClock
		p.Scene.Environment = native
		w.Mode = "Combined"
		p.setWeatherProfile(weatherProfile{visibility: render3d.Good})
		if p.forecastEnvironment(native) != nil || p.weatherLayer(m, w, native).effect != "" {
			t.Fatal("native burst leaked")
		}
		if tc.world == "PHIL" {
			p.setWeatherProfile(weatherProfile{visibility: render3d.Limited, effect: "Fog"})
			if l := p.weatherLayer(m, w, native); l.effect != "Fog" || l.underFog {
				t.Fatal("unselected shower", l)
			}
			w.Force = "Storm"
			if p.weatherLayer(m, w, native).effect != "Storm" {
				t.Fatal("forced preview unavailable")
			}
		}
	}
}
