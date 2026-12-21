//go:build devtools

package menus

import (
	"fmt"
	"gunship2000-assets/internal/atmosphere"
)

// Select generated missions, read their actual S-2 page and advance the
// disposable flight to an event. No environmental flags, draws or weather
// schedule are injected. The supplied starting camera is a test fixture.
func weatherFlights(flights map[string]suppliedFlight) {
	low := flights["gl2-EURO9"]
	enter := low.start
	low.prepare = func(c *FrontEnd) error {
		c.Mission.Settings.Visibility = 1
		c.Mission.Data.Conditions.Flags = c.Mission.Data.Conditions.Flags&^0x300 | 0x100
		return nil
	}
	low.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
		if err := enter(c, meta); err != nil {
			return err
		}
		return settleWeatherCamera(c, meta)
	}
	flights["gl2-low-city"] = low
	for _, route := range []struct {
		name, world string
		seed        int64
	}{
		{"gulf-skipped", "GULF5", 269}, {"gulf-limited", "GULF5", 63},
		{"gulf-fog", "GULF5", 209}, {"phil-fog", "PHIL1", 379}, {"phil-fog-rain", "PHIL1", 379},
		{"europe", "EURO9", 215}, {"gulf", "GULF5", 269}, {"tropical", "PHIL1", 97},
		{"showers", "PHIL1", 111}, {"polar", "ANTC3", 44}, {"snow", "ANTC3", 90}, {"aurora", "ANTC3", 21},
	} {
		f := flights["gl2-"+route.world]
		f.profile.seed = route.seed
		f.prepare = func(c *FrontEnd) error {
			c.Mission.Settings.Visibility = 1
			if route.name == "gulf-skipped" {
				return nil
			}
			c.Mission.View.SetPaper(1)
			c.Mission.View.IntelligenceText()
			return nil
		}
		start := f.start
		f.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
			if err := start(c, meta); err != nil {
				return err
			}
			p := c.Rendering
			m := c.Mission.Data
			cl := missionClimate(m, p.Initialized.Switches, p.descriptor())
			if route.name == "gulf-limited" && cl.possible() == "" {
				return nil
			}
			if cl.possible() == "" {
				return fmt.Errorf("ineligible weather fixture %s profile %d", route.world, p.descriptor())
			}
			w := atmosphere.Original()
			w.Mode = "Combined"
			for range 1800 {
				if c.Rendering != p || p.Flight == nil || p.Paused {
					break
				}
				phase := missionPhase(p.Flight.Steps, p.Flight.ElapsedDA)
				art := cl.layer(m, w, p.Scene.Environment, phase)
				if art.weight >= .95 && (route.name != "phil-fog-rain" || art.underFog) {
					fmt.Printf("Generated %s seed=%d profile=%d effect=%s wind=%.3f km/h temp=%.3f C phase=%d steps=%d\n", route.world, route.seed, p.descriptor(), art.effect, cl.windKmh, cl.temperatureC, phase, p.Flight.Steps)
					if cl.groundFog() {
						if route.world == "PHIL1" {
							// Use the existing lowland traffic viewpoint, including for the
							// later rain interval, without replacing the generated conditions.
							if err := flights["gl2-traffic"].start(c, meta); err != nil {
								return err
							}
						}
						return settleWeatherCamera(c, meta)
					}
					meta.Pose = p.Flight.State.Pose
					return nil
				}
				if err := c.AdvanceRendering(.2); err != nil {
					return err
				}
			}
			return fmt.Errorf("no active %s interval for %s/%d", cl.possible(), route.world, route.seed)
		}
		flights["gl2-auto-"+route.name] = f
	}
}

func settleWeatherCamera(c *FrontEnd, meta *DevelopmentScenario) error {
	p := c.Rendering
	s := p.Flight.State
	s.Pose.Height = s.ContactHeight + 96
	s.HeightTarget = s.Pose.Height
	s.RadarAltitude = 94
	p.publishFlight()
	// The external camera has its own smoothed height. Settle it at
	// the inspection altitude before handing the flight to the user.
	for range 10 {
		if err := p.ViewControls.Tick(p.cameraInputs(), p.Renderer.Assets); err != nil {
			return err
		}
	}
	p.publishView()
	p.resetPresentation()
	meta.Pose = s.Pose
	return nil
}
