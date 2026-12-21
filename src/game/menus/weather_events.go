package menus

import (
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/atmosphere"
)

// Only display clients call these helpers. All comparisons use unrounded SI
// conversions from the immutable mission record, including signed temperatures.
type climate struct {
	region                string
	windKmh, temperatureC float64
	night, reduced        bool
	visibility            render3d.Visibility
}

func missionClimate(m *state.MissionData, flags uint16, v render3d.Visibility) climate {
	c := m.Conditions
	region := m.World
	if m.SourceWorld != nil {
		region = m.SourceWorld.TerrainName
	}
	if len(region) > 4 {
		region = region[:4]
	}
	reduced := flags&256 != 0
	if v.Attenuates() {
		reduced = v == render3d.Poor || v == render3d.Limited
	}
	return climate{region, float64(c.WindSpeed) * 1.852, (float64(c.Temperature) - 32) * 5 / 9, flags&512 != 0, reduced, v}
}

// Visibility previews can suppress weather. A preview cannot invent
// a missing Poor descriptor for dust or a clear night for an aurora.
func (c *climate) restrictPreview(v render3d.Visibility) {
	if !v.Attenuates() {
		return
	}
	if v == render3d.Excellent || v == render3d.Good {
		if c.reduced {
			c.night = false
		}
		c.reduced = false
	} else if !c.reduced {
		c.night = false
	}
	if v != render3d.Poor {
		c.visibility = v
	}
}

// Ground fog is a mission condition. It does not own the original
// precipitation clock, so a Philippine burst can pass over the fog.
func (c climate) groundFog() bool {
	if !c.reduced {
		return false
	}
	if c.region == "EURO" {
		return c.windKmh == 0 && c.temperatureC >= 0 && c.temperatureC <= 4
	}
	if c.windKmh >= 20 || c.visibility != render3d.Limited && c.visibility != render3d.Poor {
		return false
	}
	return c.region == "GULF" && c.temperatureC <= 22 || c.region == "PHIL" && c.temperatureC <= 30
}

func (c climate) possible() string {
	if c.groundFog() {
		return "Fog"
	}
	if !c.reduced {
		if c.region == "ANTC" && c.night {
			return "Aurora"
		}
		return ""
	}
	switch c.region {
	case "EURO":
		if c.temperatureC <= 0 {
			return "Snow"
		}
		return "Rain"
	case "PHIL":
		if c.windKmh >= 30 {
			return "Storm"
		}
		return "Rain"
	case "ANTC":
		if c.windKmh >= 30 {
			return "Blizzard"
		}
		return "Snow"
	case "GULF":
		if c.visibility == render3d.Poor && c.windKmh >= 30 {
			return "Sandstorm"
		}
	}
	return ""
}

func fallRate(effect string, kmh float64) float32 {
	switch effect {
	case "Blizzard", "Storm":
		kmh -= 30
	case "Snow", "Rain":
	default:
		return 1
	}
	if kmh < 10 {
		return .9
	}
	if kmh < 20 {
		return 1
	}
	return 1.1
}

// ObjectHash is the launch digest, shared by live, restored and replay missions.
// SplitMix64's finalizer samples one immutable interval without a mutable RNG.
func weatherRoll(m *state.MissionData, interval uint64) uint64 {
	x := uint64(m.Inputs.Seed)
	// Resuming a suspended campaign can replace the preparation seed.
	if m.Inputs.MissionType == state.MissionCampaign && m.ObjectHash != "" {
		x = 0
	}
	for i := 0; i < len(m.ObjectHash); i++ {
		x = x*1099511628211 ^ uint64(m.ObjectHash[i])
	}
	x += 0x9e3779b97f4a7c15 * (interval + 1)
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return (x ^ (x >> 31)) % 100
}

// The clock advances six native clocks per update after its first ten.
// Use that estimate only to unwrap the published low word.
func missionPhase(steps uint64, phase uint16) uint64 {
	estimate := steps * 3 / 5
	return ((estimate + 32768 - uint64(phase)) &^ 65535) + uint64(phase)
}

// About 6.1 native phases per second. A single 256-phase shower
// has room for both ramps and a short plateau.
const weatherFade = 122

func easeWeather(phase, span uint64) float32 {
	u := min(float32(phase)/float32(span), 1)
	return u * u * (3 - 2*u)
}
func nativeEnvelope(e *render3d.EnvironmentState) float32 {
	age, left := e.EventWindow()
	ramp := min(uint64(weatherFade), (uint64(age)+uint64(left))/2)
	if ramp == 0 {
		return 1
	}
	return easeWeather(min(uint64(age)+1, uint64(left)), ramp)
}

func eventEnvelope(m *state.MissionData, phase uint64) float32 {
	const span = 384
	n := phase / span
	if n == 0 {
		return 0
	}
	active := weatherRoll(m, n) < 45
	const fade = weatherFade
	if phase%span < fade && active != (n > 1 && weatherRoll(m, n-1) < 45) {
		w := easeWeather(phase%span, fade)
		if active {
			return w
		}
		return 1 - w
	}
	if active {
		return 1
	}
	return 0
}

type artisticLayer struct {
	effect         string
	weight, fall   float32
	cool, underFog bool
}

// Only advertise aurora on the nights selected by the same launch hash.
func auroraSelected(m *state.MissionData) bool { return weatherRoll(m, 0) < 25 }

func (c climate) layer(m *state.MissionData, w atmosphere.Weather, e *render3d.EnvironmentState, phase uint64) artisticLayer {
	selected := c.possible()
	if selected == "Aurora" && !auroraSelected(m) {
		selected = ""
	}
	return c.selectedLayer(m, w, e, phase, selected)
}

func (c climate) selectedLayer(m *state.MissionData, w atmosphere.Weather, e *render3d.EnvironmentState, phase uint64, selected string) artisticLayer {
	effect := w.Force
	weight := float32(1)
	if effect == "" || effect == "Automatic" {
		if w.Mode != "Combined" && w.Mode != "Enhanced" {
			return artisticLayer{}
		}
		effect = selected
		if effect == "" {
			return artisticLayer{}
		}
		if effect == "Fog" || effect == "Fog+Rain" {
			if c.region == "PHIL" && e != nil && e.Precipitation() {
				return artisticLayer{effect: "Rain", weight: nativeEnvelope(e), fall: fallRate("Rain", c.windKmh), underFog: true}
			}
			return artisticLayer{effect: "Fog", weight: 1, fall: 1}
		}
		switch c.region {
		case "PHIL":
			if e == nil || !e.Precipitation() {
				return artisticLayer{}
			}
			weight = nativeEnvelope(e)
		case "ANTC":
			if effect != "Aurora" {
				if e == nil || e.PulseRemaining == 0 {
					return artisticLayer{}
				}
				weight = nativeEnvelope(e)
			}
		case "EURO", "GULF":
			weight = eventEnvelope(m, phase)
		}
	}
	if weight == 0 {
		return artisticLayer{}
	}
	return artisticLayer{effect: effect, weight: weight, fall: fallRate(effect, c.windKmh), cool: c.region == "EURO" && effect == "Snow"}
}

// Generated missions already have a joint outcome. Other sources retain
// the original Intel, climate and explicit demonstration rules.
func (v *BriefingView) outlook() string {
	if !v.combinedForecast {
		return ""
	}
	flags := v.Mission.Conditions.Flags
	if v.forecastClear {
		flags &^= 256
	}
	effect := v.forecast.effect
	if v.forecast.visibility == 0 || v.forecastClear {
		effect = missionClimate(v.Mission, flags, v.intel.description(flags)).possible()
		if effect == "Aurora" && !auroraSelected(v.Mission) {
			effect = ""
		}
	}
	if v.forecastDemo != "" && !v.forecastClear {
		effect = v.forecastDemo
	}
	switch effect {
	case "Fog+Rain":
		return "Ground fog. Rain possible."
	case "Fog":
		return "Ground fog possible."
	case "Rain":
		return "Rain possible."
	case "Snow":
		return "Snow showers possible."
	case "Blizzard":
		return "Blizzards possible."
	case "Storm":
		return "Storms possible."
	case "Aurora":
		return "Aurora possible."
	case "Sandstorm":
		return "Sandstorms possible."
	}
	return ""
}

// Both the GL batch and the held menu inspect this same published state.
func (p *RenderingPreview) weatherLayer(m *state.MissionData, w atmosphere.Weather, e *render3d.EnvironmentState) artisticLayer {
	if w.Mode == "Original" {
		return artisticLayer{}
	}
	if p.Initialized == nil || p.Flight == nil || m == nil {
		return artisticLayer{}
	}
	cl := missionClimate(m, p.Initialized.Switches, p.descriptor())
	if p.generatedMode(w.Mode) {
		f := p.forecast
		cl.windKmh = float64(f.windKnots) * 1.852
		cl.temperatureC = float64(f.temperatureC)
		cl.visibility, cl.reduced = f.visibility, f.reduced()
		// Temporary visibility may suppress an incompatible effect, never
		// promote Reduced to a sandstorm or a clear preview to an aurora.
		selected := f.effect
		if p.atmosphere.Force != "" && p.atmosphere.Force != "Automatic" {
			v := p.effectiveVisibility()
			if (v >= render3d.Limited) != f.reduced() || selected == "Sandstorm" && v != render3d.Poor {
				selected = ""
			}
		}
		return cl.selectedLayer(m, w, p.forecastEnvironment(e), missionPhase(p.Flight.Steps, p.Flight.ElapsedDA), selected)
	}
	cl.restrictPreview(p.effectiveVisibility())
	phase := missionPhase(p.Flight.Steps, p.Flight.ElapsedDA)
	if p.showcase != nil && w.Force == "Automatic" && cl.reduced {
		return p.showcase(cl, phase)
	}
	return cl.layer(m, w, e, phase)
}

// One soft sky pulse in each sustained 42-second block. Offsets vary
// independently of the environment register, about 30 to 55 seconds apart.
func stormLight(m *state.MissionData, phase uint64) float32 {
	offset := 88 + weatherRoll(m, (phase/256)^0x4c4954)*80/100
	elapsed := phase % 256
	if elapsed < offset || elapsed >= offset+5 {
		return 0
	}
	return [...]float32{.042, .078, .043, .019, .006}[elapsed-offset]
}
