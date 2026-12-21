//go:build devtools

package menus

import (
	"encoding/binary"
	"fmt"
	"math"

	"gunship2000-assets/game/render3d"
	gamestate "gunship2000-assets/game/state"
	"gunship2000-assets/game/world"
)

// Each pair starts from the same prepared mission. Apply the environment
// bits before LaunchSwitches, palette selection and world initialization.
type visibilityRoute struct {
	world       string
	theatre     gamestate.Theatre
	seed        int64
	east, north uint32
	height      int16
	heading     float64
	night       bool
}

func visibilityFlights() map[string]suppliedFlight {
	suppliedFlights := make(map[string]suppliedFlight)
	for _, r := range []visibilityRoute{
		{"EURO9", gamestate.TheatreCentralEurope, 23, 163899, 453966, 4500, 230.54, false},
		{"GULF5", gamestate.TheatrePersianGulf, 20, 176128, 266240, 4300, 4, false},
		{"PHIL1", gamestate.TheatrePhilippines, 6, 389120, 241664, 4700, 198, false},
		{"ANTC3", gamestate.TheatreAntarctica, 14, 290816, 397312, 4557, 282, false},
	} {
		mission := gamestate.MissionFlight
		if r.world == "GULF5" {
			mission = gamestate.MissionSingle
		}
		profile := developmentScenarioProfile{seed: r.seed, theatre: r.theatre, mission: mission, rank: gamestate.RankCaptain, aircraft: 0, kind: -1}
		for _, lighting := range []string{"day", "night"} {
			r.night = lighting == "night"
			name := "visibility-" + r.world + "-" + lighting
			suppliedFlights[name] = suppliedFlight{profile, r.prepare, r.start}
		}
	}
	// GL2 routes deliberately leave the stored atmosphere policy alone.
	// Only the disposable devtools mission starts in the external camera.
	for _, route := range []visibilityRoute{
		{"EURO9", gamestate.TheatreCentralEurope, 23, 160622, 457176, 1800, 230, false},
		{"EURO6", gamestate.TheatreCentralEurope, 3, 231563, 132457, 3200, 305, false},
		{"EURO7", gamestate.TheatreCentralEurope, 1, 90592, 434456, 2900, 255, false},
		{"PHIL1", gamestate.TheatrePhilippines, 6, 231563, 99689, 3100, 305, false},
		{"GULF5", gamestate.TheatrePersianGulf, 20, 176128, 266240, 4300, 4, false},
		{"ANTC3", gamestate.TheatreAntarctica, 14, 290816, 397312, 4557, 282, false},
	} {
		mission := gamestate.MissionFlight
		if route.world == "GULF5" {
			mission = gamestate.MissionSingle
		}
		profile := developmentScenarioProfile{seed: route.seed, theatre: route.theatre, mission: mission, rank: gamestate.RankCaptain, aircraft: 0, kind: -1}
		for _, high := range []bool{false, true} {
			if high && route.world != "EURO6" && route.world != "EURO9" {
				continue
			}
			v := route
			id := "gl2-" + route.world
			if high && v.world == "EURO6" {
				id += "-fields"
				v.east, v.north, v.height, v.heading = 258048, 263360, 1150, 0
			} else if high {
				id += "-high"
				v.height = 12500
			}
			suppliedFlights[id] = suppliedFlight{profile, func(c *FrontEnd) error {
				c.Mission.Data.Conditions.Flags &^= 0x200 // daylight inspection route
				if c.Mission.Data.SourceWorld.TerrainName != v.world {
					return fmt.Errorf("unexpected GL2 world")
				}
				return nil
			}, func(c *FrontEnd, meta *DevelopmentScenario) error {
				if err := v.start(c, meta); err != nil {
					return err
				}
				p := c.Rendering
				if ok, e := p.ViewControls.Select(5, false, p.cameraInputs(), p.Renderer.Assets); !ok || e != nil {
					return fmt.Errorf("GL2 external view unavailable: %v", e)
				}
				p.publishView()
				p.resetPresentation()
				return nil
			}}
		}
	}
	// These additional private flights use existing initialized rows. No
	// formation, motion or placement policy is changed in ordinary missions.
	for _, route := range []struct {
		name, base  string
		east, north uint32
		heading     float64
	}{
		{"formation", "EURO9", 160622, 457176, 230},
		{"maritime", "GULF5", 446464, 286816, 0},
		{"traffic", "PHIL1", 374236, 138360, 0},
	} {
		f := suppliedFlights["gl2-"+route.base]
		suppliedFlights["gl2-"+route.name] = suppliedFlight{f.profile, f.prepare, func(c *FrontEnd, meta *DevelopmentScenario) error {
			v := visibilityRoute{world: route.base, east: route.east, north: route.north, height: 1400, heading: route.heading}
			if route.name == "formation" {
				v.height = 2200
			}
			if err := v.start(c, meta); err != nil {
				return err
			}
			p := c.Rendering
			if route.name == "formation" {
				n, e := p.Flight.Combat.StageDevelopmentFormation()
				if e != nil {
					return e
				}
				meta.Adjustments = append(meta.Adjustments, fmt.Sprintf("Source formation initialization for %d followers", n))
				p.publishFlight()
			}
			if ok, e := p.ViewControls.Select(5, route.name == "formation", p.cameraInputs(), p.Renderer.Assets); !ok || e != nil {
				return fmt.Errorf("external camera unavailable: %v", e)
			}
			p.publishView()
			p.resetPresentation()
			return nil
		}}
	}
	// These inspection starts use the existing authorised development flight,
	// including the normal aircraft selection and camera eligibility checks.
	for _, route := range []struct {
		name          string
		aircraft, key int
	}{
		{"cockpit", 0, 1}, {"mast", 1, 2}, {"cobra", 2, 5}, {"cobra-cockpit", 2, 1}, {"panel", 0, 1},
		{"cockpit-0", 0, 1}, {"cockpit-1", 1, 1}, {"cockpit-2", 2, 1}, {"cockpit-3", 3, 1},
		{"cockpit-4", 4, 1}, {"cockpit-5", 5, 1}, {"cockpit-6", 6, 1}, {"cockpit-7", 7, 1},
	} {
		f := suppliedFlights["gl2-EURO9"]
		if route.name == "panel" {
			f = suppliedFlights["gl2-GULF5"]
		}
		f.profile.aircraft = route.aircraft
		start := f.start
		f.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
			if err := start(c, meta); err != nil {
				return err
			}
			p := c.Rendering
			if ok, e := p.ViewControls.Select(route.key, false, p.cameraInputs(), p.Renderer.Assets); !ok || e != nil {
				return fmt.Errorf("unavailable F%d: %v", route.key, e)
			}
			p.publishView()
			p.resetPresentation()
			if route.name == "panel" {
				// Only this disposable inspection requests a specific initial display.
				p.Cockpit.PrimaryMFD = 5
				p.Scene.GraphicsOptions |= 8
			}
			fmt.Printf("GL5 route %s cockpit=%d camera=%d\n", route.name, p.Cockpit.AircraftID, p.Cockpit.CameraMode)
			return nil
		}
		suppliedFlights["gl2-"+route.name] = f
	}
	// Reduced weather test flights. Select the mission bank before launch,
	// then fast-forward a private environment through a real eligible event.
	// The older post-launch seed injection below remains a diagnostic only.
	for _, name := range []string{"rain", "pulse", "dry", "polar"} {
		id := "PHIL1"
		if name == "pulse" || name == "polar" {
			id = "ANTC3"
		}
		for _, light := range []string{"day", "night"} {
			route := suppliedFlights["gl2-"+id]
			route.prepare = func(c *FrontEnd) error {
				m := c.Mission.Data
				m.Conditions.Flags = m.Conditions.Flags&^0x300 | 0x100
				if light == "night" {
					m.Conditions.Flags |= 0x200
					m.Conditions.Hour = 22
				}
				c.Mission.Settings.Visibility = 1
				return nil
			}
			start := route.start
			route.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
				if err := start(c, meta); err != nil {
					return err
				}
				p := c.Rendering
				if name == "dry" || name == "polar" {
					return nil
				}
				env := *p.Scene.Environment
				for phase := 1; phase < 65536; phase++ {
					env.StepFlight(p.Scene.GraphicsOptions, true, uint16(phase))
					env.FinishFlightFrame()
					if name == "rain" && env.Precipitation() || name == "pulse" && env.PulseVisible && env.PulseAmplitude >= 12 {
						env.CompassDraw = 0
						env.CompassShown = 0
						p.Scene.Environment = &env
						p.PaletteState.PublishWeather(&env)
						p.resetPresentation()
						fmt.Printf("Reduced fixture %s %04x %s phase=%d scatter=%t pulse=%d\n", id, p.Initialized.Switches, p.Scene.PaletteBank, phase, env.Precipitation(), env.PulseAmplitude)
						return nil
					}
				}
				return fmt.Errorf("no active interval for %s", name)
			}
			suppliedFlights["gl2-"+name+"-"+light] = route
		}
	}
	// These private witnesses prime a copy of the visual state only.
	// Each uses the existing flight start and the normal weather generator.
	for _, name := range []string{"storm", "clear", "pulse"} {
		id := "PHIL1"
		if name == "pulse" {
			id = "ANTC3"
		}
		route := suppliedFlights["gl2-"+id]
		start := route.start
		route.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
			if err := start(c, meta); err != nil {
				return err
			}
			p := c.Rendering
			env := &render3d.EnvironmentState{Prefix: id[:4], Switches: 0x100, RNG: 0x3ffc, Phase: 255}
			if name == "clear" {
				env.Switches = 0
			}
			if name == "pulse" {
				env.PulseRemaining = 300
			}
			env.Step(p.Scene.GraphicsOptions | 16)
			p.Scene.Environment = env
			p.resetPresentation()
			fmt.Printf("GL5 visual witness %s seed=%d pulse=%t\n", name, env.PixelSeed, env.PulseVisible)
			return nil
		}
		suppliedFlights["gl2-"+name] = route
	}
	weatherFlights(suppliedFlights)
	briefingFlights(suppliedFlights)
	// A genuine campaign start. Stop before loadout, because the default
	// comparison Apache is itself unavailable on this briefing.
	suppliedFlights["gl2-armorer"] = suppliedFlight{profile: developmentScenarioProfile{seed: 28, theatre: gamestate.TheatrePersianGulf, mission: gamestate.MissionCampaign, rank: gamestate.RankCaptain, kind: -1}}
	for _, r := range []visibilityRoute{
		{world: "GULF5", east: 48*8192 + 3900, north: 37*8192 + 4096, height: 1400, heading: 80},
		{world: "EURO7", east: 20*8192 + 3500, north: 37*8192 + 4096, height: 1400, heading: 10},
	} {
		f := suppliedFlights["gl2-"+r.world]
		f.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
			if err := r.start(c, meta); err != nil {
				return err
			}
			p := c.Rendering
			s := p.Flight.State
			s.Pose.Height = s.ContactHeight + 290
			s.HeightTarget = s.Pose.Height
			s.RadarAltitude = 288
			s.Pose.Angles[0] = 62000
			p.publishFlight()
			p.ViewControls = render3d.NewCameraController(p.cameraInputs())
			if err := p.ViewControls.Tick(p.cameraInputs(), p.Renderer.Assets); err != nil {
				return err
			}
			p.publishView()
			p.resetPresentation()
			meta.Pose = s.Pose
			return nil
		}
		suppliedFlights["gl2-coast-"+r.world] = f
	}
	// Close inspection positions in unmodified prepared cells.
	for _, q := range []struct {
		name, world string
		x, z        uint32
		feet        int16
	}{
		{"roads", "GULF5", 233472, 266200, 85},
		{"runway", "EURO7", 233000, 99700, 115},
		{"base", "EURO7", 141860, 100950, 120},
		{"farp", "EURO7", 461348, 109140, 120},
		{"hills-europe", "EURO6", 283872, 347600, 135},
		{"hills-gulf", "GULF5", 348160, 282624, 135},
		{"hills-phil", "PHIL1", 321687, 200371, 135},
		{"hills-antarctica", "ANTC3", 167936, 375284, 70},
		{"checkerboards", "GULF5", 257998, 266440, 60},
		{"jungle", "PHIL1", 199704, 248126, 70},
		{"water-europe", "EURO6", 363944, 290516, 153},
		{"water-phil", "PHIL1", 249856, 290143, 50},
		{"water-carrier", "GULF5", 478040, 465940, 172},
		{"water-gulf", "GULF5", 404879, 284297, 50},
		{"water-antarctica", "ANTC3", 241589, 454431, 50},
		{"water-night", "PHIL1", 249856, 290143, 50},
		{"water-wind", "PHIL1", 249856, 290143, 50},
		{"coast", "PHIL1", 240382, 282872, 55},
		{"grass", "EURO6", 249431, 268288, 30},
		{"sand", "GULF5", 256000, 258423, 30},
		{"snow", "ANTC3", 264343, 355519, 30},
		{"gravel", "PHIL1", 258048, 176128, 30},
		{"beach", "PHIL1", 240382, 281468, 30},
		{"fields", "EURO6", 258198, 263700, 45},
		{"low-flight", "EURO6", 356352, 345512, 16},
		{"altitude", "EURO6", 249431, 268288, 120},
		{"paving", "ANTC3", 397312, 307200, 30},
	} {
		f := suppliedFlights["gl2-"+q.world]
		f.start = func(c *FrontEnd, meta *DevelopmentScenario) error {
			base, err := c.Rendering.Renderer.Assets.TerrainHeight(q.world, world.QueryPose{H0: q.x, H1: q.z, Height: 32767})
			if err != nil {
				return err
			}
			v := visibilityRoute{world: q.world, east: q.x, north: q.z, height: base + 2 + (q.feet*64+25)/50}
			if err := v.launch(c, meta, 16); err != nil {
				return err
			}
			// Terrain-following automatic height is a clearance, while
			// the initial pose is absolute (even over a recessed river).
			if c.Rendering.Initialized.Switches&0x40 != 0 {
				c.Rendering.Flight.State.HeightTarget = v.height - base
			}
			return nil
		}
		if q.name == "water-carrier" {
			f.profile.seed = 68
		}
		if q.name == "water-night" || q.name == "water-wind" {
			f.prepare = func(c *FrontEnd) error {
				m := c.Mission.Data
				if q.name == "water-night" {
					m.Conditions.Flags = m.Conditions.Flags&^0x300 | 512
					m.Conditions.Hour = 22
				} else {
					m.Conditions.WindSpeed = 16
				}
				return nil
			}
		}
		suppliedFlights["gl2-ground-"+q.name] = f
	}
	return suppliedFlights
}

var comparisonFlights = visibilityFlights()

// IsVisibilityFlight distinguishes live comparisons from paused fixtures.
func IsVisibilityFlight(name string) bool { _, ok := comparisonFlights[name]; return ok }

// ConfigureTestScenario starts a supplied flight or an existing paused fixture.
func (c *FrontEnd) ConfigureTestScenario(name string) (*DevelopmentScenario, error) {
	if f, ok := comparisonFlights[name]; ok {
		return c.configureDevelopmentScenario(name, &f)
	}
	return c.ConfigureDevelopmentScenario(name)
}

func (route visibilityRoute) prepare(c *FrontEnd) error {
	m := c.Mission.Data
	if m.SourceWorld.TerrainName != route.world {
		return fmt.Errorf("visibility fixture expected %s, got %s", route.world, m.SourceWorld.TerrainName)
	}
	m.Conditions.Flags &^= 0x300
	if route.night {
		m.Conditions.Flags |= 0x200
		m.Conditions.Hour = 22
	}
	switch c.Atmosphere.Force {
	case "Excellent", "Good":
	case "Poor", "Limited":
		m.Conditions.Flags |= 0x100
	default:
		return fmt.Errorf("visibility fixture needs a specific Force Visibility preference")
	}
	c.Mission.Settings.Visibility = 1
	return nil
}

func (route visibilityRoute) start(c *FrontEnd, meta *DevelopmentScenario) error {
	return route.launch(c, meta, 1000)
}
func (route visibilityRoute) launch(c *FrontEnd, meta *DevelopmentScenario, minimum int16) error {
	p := c.Rendering
	name := route.world
	flags := c.Mission.Data.Conditions.Flags
	if p.Scene.World != name || p.Initialized.Switches&0x300 != flags&0x300 || p.Scene.PaletteBank != render3d.EnvironmentPalette(flags) {
		return fmt.Errorf("unexpected launch environment for %s: %04x %s", name, p.Initialized.Switches, p.Scene.PaletteBank)
	}
	support, err := p.Renderer.Assets.TerrainHeight(name, world.QueryPose{H0: route.east, H1: route.north, Height: 32767})
	if err != nil {
		return err
	}
	if route.height-support < minimum {
		return fmt.Errorf("insufficient test-flight clearance")
	}
	var point [62]byte
	binary.LittleEndian.PutUint32(point[34:], route.east)
	binary.LittleEndian.PutUint32(point[38:], route.north)
	if err := c.developmentScenarioPose(point, false, route.height-support, 1, 0); err != nil {
		return err
	}

	s := p.Flight.State
	s.Pose.Height = route.height
	s.Pose.Angles = [3]uint16{uint16(65536 - 1456), uint16(math.Round(route.heading * 65536 / 360)), 0}
	s.Forward, s.IndicatedSpeed, s.CruiseSpeed = 80, 80, 80
	s.HeightControl, s.HeightTarget = 1, route.height
	s.RadarAltitude = route.height - s.ContactHeight - 2
	p.Paused, p.Flight.Paused = false, false
	p.clearFlightInput()
	p.publishFlight()
	p.ViewControls = render3d.NewCameraController(p.cameraInputs())
	if err := p.ViewControls.Tick(p.cameraInputs(), p.Renderer.Assets); err != nil {
		return err
	}
	p.publishView()
	p.resetPresentation()
	c.fade = nil
	c.Message = ""

	meta.Paused, meta.Pose = false, s.Pose
	meta.Stage = "airborne visibility comparison"
	meta.Adjustments = []string{"Disposable pilot and deterministic prepared mission", "Supplied environment, pose and forward motion before first logical update"}
	fmt.Printf("visibility %s %s %s resolved=%d switches=%04x speed=%d pose=%+v tuning=%+v\n", name, p.Scene.PaletteBank, p.atmosphere.Force, p.glAtmosphere(), p.Initialized.Switches, s.Forward, s.Pose, p.atmosphere)
	return nil
}
