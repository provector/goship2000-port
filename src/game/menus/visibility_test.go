package menus

import (
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	gs "gunship2000-assets/game/state"
	"math/rand"
	"testing"
)

func TestIntelSelectionLifetime(t *testing.T) {
	for _, modern := range []bool{false, true} {
		for _, reduced := range []bool{false, true} {
			for _, first := range []int{0, 1} {
				seed := int64(0)
				for rand.New(rand.NewSource(seed)).Intn(2) != first {
					seed++
				}
				ref := rand.New(rand.NewSource(seed))
				m := new(gs.MissionData)
				if reduced {
					m.Conditions.Flags = 256
				}
				v := &BriefingView{Mission: m, page: -1, effects: rand.New(rand.NewSource(seed)), intel: intelVisibility{modern: modern}}
				c := FrontEnd{ModernVisibility: modern, Mission: &MissionSession{View: v, Data: m}}
				final := &FinalPreflightConfiguration{Mission: m}
				final.Settings.Visibility = 1
				flags := uint16(m.Conditions.Flags)
				if c.launchVisibility(final, flags) != 0 {
					t.Fatal("skipped")
				}
				for k := 0; k < 20; k++ {
					v.EnterPapers(1)
					want := ref.Intn(2)
					if modern {
						want = first
					}
					if v.presentVisibility() != want || v.presentVisibility() != want || ref.Int63() != v.effects.Int63() {
						t.Fatal("selection or RNG", k)
					}
				}
				want := render3d.UnknownVisibility
				if modern {
					want = [2]render3d.Visibility{render3d.Good, render3d.Excellent}[first]
					if reduced {
						want = [2]render3d.Visibility{render3d.Poor, render3d.Limited}[first]
					}
				}
				if c.launchVisibility(final, flags) != want || c.launchVisibility(final, flags^256) != 0 {
					t.Fatal("descriptor")
				}
				final.Settings.Visibility = 0
				if c.launchVisibility(final, 0) != 0 {
					t.Fatal("clear")
				}
				final.Settings.Visibility = 1
				final.Mission = new(gs.MissionData)
				if c.launchVisibility(final, flags) != 0 {
					t.Fatal("new mission")
				}
			}
		}
	}
}

func TestVisibilityPointAndPlayback(t *testing.T) {
	a, _ := benchmarkScenes(t)
	f := rendererFilm(t)
	q, err := NewFilmPlayback(a, f, configuration.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	c := FrontEnd{ModernVisibility: true}
	c.restoreVisibility(q)
	p := q.Preview()
	if p.visibility != render3d.UnknownVisibility {
		t.Fatal("historical film")
	}
	before := p.FilmCheckpoint()
	c.rememberVisibility(f, filmDescription{software: render3d.Good, flight: render3d.Good})
	c.restoreVisibility(q)
	if p.visibility != render3d.Good {
		t.Fatal("same session")
	}
	if diff := compareFilmCheckpoint(before, p.FilmCheckpoint()); diff != "" {
		t.Fatal(diff)
	}
	p.weatherClock = &render3d.EnvironmentState{Prefix: "PHIL", Switches: 256, RNG: 8}
	point, err := p.copyPointScene()
	if err != nil {
		t.Fatal(err)
	}
	p.visibility = render3d.Poor
	p.weatherClock.StepFlight(16, true, 256)
	if point.weatherClock == nil || point.weatherClock.Phase != 0 || point.weatherClock.RNG != 8 || p.weatherClock.RNG == 8 {
		t.Fatal("mission point shares presentation clock")
	}
	if point.visibility != render3d.Good {
		t.Fatal("point lost frozen selection")
	}
	other := *f
	other.Launch = append([]byte("other"), f.Launch...)
	q.Film = &other
	c.restoreVisibility(q)
	if p.visibility != render3d.UnknownVisibility {
		t.Fatal("different launch with same ID")
	}
}
