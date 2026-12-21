package menus

import (
	"math/rand"
	"testing"

	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/atmosphere"
)

func TestFlightDescriptionWithoutIntel(t *testing.T) {
	for seed, want := range map[int64]r.Visibility{63: r.Limited, 269: r.Poor} {
		for _, visit := range []bool{false, true} {
			m := new(state.MissionData)
			m.Conditions.Flags = 256
			uiSeed := seed ^ 0x61c8864680b583eb
			ref := rand.New(rand.NewSource(uiSeed))
			v := &BriefingView{Mission: m, page: -1, effects: rand.New(rand.NewSource(uiSeed)), intel: intelVisibility{modern: true, seed: &uiSeed}}
			c := FrontEnd{ModernVisibility: true, Mission: &MissionSession{View: v, Data: m}}
			f := &FinalPreflightConfiguration{Mission: m}
			f.Settings.Visibility = 1
			if visit {
				for range 37 {
					v.effects.Int63()
					ref.Int63()
				}
				for range 3 {
					v.EnterPapers(1)
					ref.Intn(2)
					if v.presentVisibility() != int(r.Poor-want) {
						t.Fatal(seed, "Intel")
					}
				}
			}
			for range 2 {
				if c.flightVisibility(f, 256) != want || ref.Int63() != v.effects.Int63() {
					t.Fatal(seed, visit)
				}
			}
			if !visit && c.launchVisibility(f, 256) != 0 {
				t.Fatal("skipped Intel changed software")
			}
			f.Settings.Visibility = 0
			if c.flightVisibility(f, 0) != 0 {
				t.Fatal("preflight Clear")
			}
		}
	}
	p := RenderingPreview{modernAir: true, Initialized: &state.InitializedMission{Switches: 256}}
	if p.glAtmosphere() != r.Limited || p.descriptor() != 0 || p.displayVisibility() != 0 {
		t.Fatal("category leaked")
	}
	p.modernAir = false
	if p.glAtmosphere() != 0 {
		t.Fatal("Original")
	}
}

func TestGroundFogAndRain(t *testing.T) {
	w := atmosphere.Original()
	w.Mode = "Combined"
	for region, limit := range map[string]float64{"GULF": 22, "PHIL": 30, "EURO": 4} {
		m := &state.MissionData{World: region}
		c := climate{region: region, temperatureC: limit, visibility: r.Limited, reduced: true}
		if region != "EURO" {
			c.windKmh = 19.999
		}
		for _, phase := range []uint64{0, 1, 256, 384, 420, 777, 65536, 200000} {
			if a := c.layer(m, w, nil, phase); a.effect != "Fog" || a.weight != 1 {
				t.Fatal(c, phase, a)
			}
		}
		c.temperatureC += .001
		if c.groundFog() {
			t.Fatal("temperature", region)
		}
		c.temperatureC = limit
		c.windKmh = 20
		if c.groundFog() {
			t.Fatal("wind", region)
		}
		c.windKmh = 0
		c.reduced = false
		if c.groundFog() {
			t.Fatal("clear")
		}
		c.reduced = true
		m.Conditions.Flags = 256
		m.Conditions.Temperature = 60
		v := BriefingView{Mission: m, combinedForecast: true, intel: intelVisibility{modern: true, shown: true, category: 256}}
		if region != "EURO" {
			if v.outlook() != "Ground fog possible." {
				t.Fatal(region, v.outlook())
			}
			c.visibility = 0
			if c.groundFog() {
				t.Fatal("unconfirmed")
			}
		}
	}
	e := r.EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 0x3ffc}
	c := climate{region: "PHIL", temperatureC: 28, windKmh: 11, reduced: true, visibility: r.Poor}
	old := e
	if a := c.layer(nil, w, &e, 255); a.effect != "Fog" {
		t.Fatal(a)
	}
	e.Step(16)
	old.Step(16)
	if a := c.layer(nil, w, &e, 256); a.effect != "Rain" || !a.underFog || a.fall != 1 || e.PixelSeed != old.PixelSeed || !old.Precipitation() {
		t.Fatal(a)
	}
	w.Force = "Blizzard"
	if a := c.layer(nil, w, &e, 256); a.effect != "Blizzard" || a.underFog {
		t.Fatal("forced")
	}
}

func TestIndependentWeatherDraft(t *testing.T) {
	g := graphicsOptions{}
	g.gpu.Weather = atmosphere.Original()
	g.gpu.Weather.Mode = "Combined"
	g.page = debugWeather
	g.row = 2
	initial := g.gpu
	g.debugAdjust(1)
	if initial != g.gpu {
		t.Fatal("idle Automatic edit")
	}
	g.combinedEffect = "Rain"
	g.debugAdjust(-1)
	g.row = 1
	for range 4 {
		g.debugAdjust(1)
	}
	if g.weatherEffect() != "Fog" {
		t.Fatal(g.weatherEffect())
	}
	g.row = 4
	g.debugAdjust(1)
	g.row = 1
	for range 2 {
		g.debugAdjust(-1)
	}
	_, _, levels := g.debugRows()
	if levels[2] != 49 || levels[4] != 50 || g.gpu.Weather.Gains("Fog")[2] != 163 {
		t.Fatal(levels)
	}
	g.row = 6
	g.debugAdjust(1)
	if g.gpu.Weather.RainTrim != 1 {
		t.Fatal("rain slider")
	}
	g.row = 7
	if !g.debugAction() || g.gpu.Weather.RainTrim != 0 || g.gpu.Weather.Gains("Rain")[0] != 200 || g.gpu.Weather.Gains("Fog")[2] != 163 || g.gpu.Weather.Mode != "Combined" {
		t.Fatal("reset")
	}
}
