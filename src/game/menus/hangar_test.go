//go:build devtools

package menus

import (
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/replay"
	"os"
	"testing"
)

// Historical launch witnesses. This diagnoses the source placement independently
// of line of sight. It does not assert that penetrating a wall is acceptable.
func TestAntarcticLaunchFootprints(t *testing.T) {
	for _, route := range []string{"gl6-natural-aurora", "gl6-hangar", "gl6-hangar-gulf", "gl6-hangar-euro", "gl6-hangar-phil"} {
		c := missionController(t)
		a, err := assets.LoadFrontEndAssets(os.Getenv("GS2000_TEST_MISSIONS"))
		if err != nil {
			t.Fatal(err)
		}
		c.Office.Assets = a
		c.Menus = a.Menus
		c.ConfigurePreflightGPS(false, t.TempDir())
		f := comparisonFlights[route]
		if _, err := c.configureDevelopmentScenario(route, &f); err != nil {
			t.Fatal(err)
		}
		c.FilmDirectory = t.TempDir()
		for _, key := range []int{3, 9, 9} {
			if err := c.developmentScenarioClick(key); err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; c.Screen != ScreenScene && i < 300; i++ {
			if err := c.Tick(); err != nil {
				t.Fatal(err)
			}
			c.MarkScenePresented()
			if err := c.AdvanceSceneInitialization(1. / 60); err != nil {
				t.Fatal(err)
			}
		}
		if c.Rendering == nil || c.Rendering.Initialized == nil {
			t.Fatal("no live scene", c.Screen, c.Message)
		}
		m := c.Rendering.Initialized
		defer c.AbandonFilmRecording()
		if c.Rendering.launchRelocated != (route != "gl6-natural-aurora") {
			t.Fatal(route, "wrong policy")
		}
		check := func() {
			for _, follower := range m.Entities[1:5] {
				assets := c.Rendering.Renderer.Assets
				roof := assets.Geometries[assets.Models[46]]
				// Model 46's section 50 units above grade excludes the apron at z=300.
				var x, z int
				for _, v := range roof.Vertices {
					if v[1] == 50 {
						x = max(x, int(v[0]))
						z = max(z, int(v[2]))
					}
				}
				if x != 125 || z != 200 {
					t.Fatal("hangar section", x, z)
				}
				inside, seen := false, false
				for _, u := range m.Entities[5:] {
					if u.ModelID != 46 {
						continue
					}
					seen = true
					dx := int(follower.Pose.H0) - int(u.Pose.H0)
					dz := int(follower.Pose.H1) - int(u.Pose.H1)
					if dx > -x && dx < x && dz > -z && dz < z && int(follower.Pose.Height) < int(u.Pose.Height)+50 {
						inside = true
					}
				}

				if !seen || inside {
					t.Fatal(route, follower.ID, follower.Pose, "missing hangar or follower inside solid roof section")
				}
			}
		}
		check()
		// GL6a seed 19 put INDIA 2 at (314292,290316), inside model 46.
		// Check advancing flight too. P1 must not tow it back into the wall.
		c.FadeMilliseconds = 0
		for tick := range 340 {
			var a Actions
			if tick == 5 {
				a.FlightCommands = []int{2}
			}
			if tick >= 254 && tick < 286 {
				a.FlightCommands = []int{0}
			}
			if err := c.Handle(a); err != nil {
				t.Fatal(err)
			}
			if err := c.AdvanceRendering(.10); err != nil {
				t.Fatal(err)
			}
			check()
		}
		t.Log(route, m.World, m.Entities[1].Pose)
		if route == "gl6-hangar" {
			if m.Entities[1].Pose.Height < 160 {
				t.Fatal("no departure")
			}
			endFilm(t, c)
			if film := verifyFilm(t, c); film.Header.Simulation != replay.LaunchClearanceCompatibility {
				t.Fatal(film.Header.Simulation)
			}
		}
	}
}

func TestGL6bLaunchPolicy(t *testing.T) {
	for _, r := range []struct {
		profile string
		correct bool
	}{
		{"", true}, {replay.LaunchClearanceCompatibility, true}, {replay.CarrierArrivalCompatibility, false}, {replay.CarrierArrivalAuthoredCompatibility, false}, {replay.R12Compatibility, false},
	} {
		c := FrontEnd{simulationProfile: r.profile}
		if c.launchClearanceProfile() != r.correct {
			t.Fatal("wrong parking mechanics for", r.profile)
		}
	}
}
