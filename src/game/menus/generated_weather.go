package menus

import (
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
)

// A presentation forecast never replaces the operational wind or signed
// Fahrenheit temperature used for load limits, flight and the S-2 readings.
type weatherProfile struct {
	visibility              render3d.Visibility
	effect                  string
	temperatureC, windKnots int
}

type regionalOutcome struct {
	weight     int
	visibility render3d.Visibility
	effect     string
}

// Each row partitions all 100 outcomes, including the dry reduced cases.
var regionalWeather = map[string][]regionalOutcome{
	"EURO": {
		{25, render3d.Excellent, ""}, {35, render3d.Good, ""},
		{16, render3d.Limited, "Rain"}, {5, render3d.Limited, "Snow"}, {4, render3d.Limited, "Fog"},
		{7, render3d.Poor, "Rain"}, {4, render3d.Poor, "Snow"}, {4, render3d.Poor, "Fog"},
	},
	"GULF": {
		{45, render3d.Excellent, ""}, {30, render3d.Good, ""},
		{15, render3d.Limited, ""}, {2, render3d.Limited, "Fog"},
		{1, render3d.Poor, ""}, {2, render3d.Poor, "Fog"}, {5, render3d.Poor, "Sandstorm"},
	},
	"PHIL": {
		{20, render3d.Excellent, ""}, {35, render3d.Good, ""},
		{18, render3d.Limited, "Rain"}, {5, render3d.Limited, "Storm"}, {2, render3d.Limited, "Fog"}, {3, render3d.Limited, "Fog+Rain"},
		{6, render3d.Poor, "Rain"}, {8, render3d.Poor, "Storm"}, {1, render3d.Poor, "Fog"}, {2, render3d.Poor, "Fog+Rain"},
	},
	"ANTC": {
		{15, render3d.Excellent, ""}, {35, render3d.Good, ""},
		{4, render3d.Limited, ""}, {21, render3d.Limited, "Snow"}, {5, render3d.Limited, "Blizzard"},
		{1, render3d.Poor, ""}, {9, render3d.Poor, "Snow"}, {10, render3d.Poor, "Blizzard"},
	},
}

func weatherOutcome(region string, roll int) regionalOutcome {
	for _, o := range regionalWeather[region] {
		if roll < o.weight {
			return o
		}
		roll -= o.weight
	}
	return regionalOutcome{}
}

func generatedWeather(m *state.MissionData) weatherProfile {
	if m.Inputs.MissionType == state.MissionSimulated || m.ObjectHash == "" {
		return weatherProfile{}
	}
	c := missionClimate(m, m.Conditions.Flags, 0)
	// Separate keys from the interval, lightning and aurora draws.
	const key = 0x5745415448455200
	o := weatherOutcome(c.region, int(weatherRoll(m, key)))
	if o.visibility == 0 {
		return weatherProfile{}
	}
	temp, wind := int(weatherRoll(m, key+1)), int(weatherRoll(m, key+2))
	p := weatherProfile{o.visibility, o.effect, 0, wind * 25 / 100}
	switch c.region {
	case "EURO":
		p.temperatureC = 5 + temp*20/100
		switch o.effect {
		case "Snow":
			p.temperatureC = -temp * 10 / 100
		case "Fog":
			p.temperatureC = temp / 20
			p.windKnots = 0
		}
	case "GULF":
		p.temperatureC = 23 + temp*21/100
		if o.effect == "Fog" {
			p.temperatureC = 13 + temp/10
		}
	case "PHIL":
		p.temperatureC = 24 + temp*11/100
		if o.effect == "Fog" || o.effect == "Fog+Rain" {
			p.temperatureC = 22 + temp*9/100
		}
	case "ANTC":
		p.temperatureC = -4 - temp*31/100
		if o.visibility <= render3d.Good && c.night && auroraSelected(m) {
			p.effect = "Aurora"
		}
	}
	// 10 knots = 18.52 km/h. The 30 km/h boundary falls between 16 and 17 knots.
	switch p.effect {
	case "Storm", "Sandstorm", "Blizzard":
		p.windKnots = 17 + wind*14/100
	case "Snow", "Rain":
		p.windKnots = 1 + wind*16/100
	case "Fog", "Fog+Rain":
		if c.region != "EURO" {
			p.windKnots = wind * 11 / 100
		}
	}
	return p
}

func (p weatherProfile) reduced() bool {
	return p.visibility == render3d.Limited || p.visibility == render3d.Poor
}

// Reuse the native signal if its gate agrees. Otherwise keep its logical
// cadence on a private copy, or suppress the signal on the display alone.
func (p weatherProfile) precipitation() bool {
	switch p.effect {
	case "Rain", "Storm", "Fog+Rain", "Snow", "Blizzard":
		return true
	}
	return false
}

func (p *RenderingPreview) setWeatherProfile(f weatherProfile) {
	p.forecast = f
	p.weatherClock = nil
	e := p.Scene.Environment
	if e != nil && (e.Prefix == "PHIL" || e.Prefix == "ANTC") && f.precipitation() && e.Switches&256 == 0 {
		p.weatherClock = &render3d.EnvironmentState{Prefix: e.Prefix, Switches: e.Switches | 256, RNG: e.RNG}
	}
}

func (p *RenderingPreview) forecastEnvironment(e *render3d.EnvironmentState) *render3d.EnvironmentState {
	if p.weatherClock != nil {
		return p.weatherClock
	}
	if !p.forecast.precipitation() && e != nil && (e.Prefix == "PHIL" || e.Prefix == "ANTC") {
		return nil
	}
	return e
}

func (p *RenderingPreview) generatedMode(mode string) bool {
	return p.forecast.visibility != 0 && (mode == "Enhanced" || mode == "Combined")
}

func (p weatherProfile) phrase() (uint16, int) {
	switch p.visibility {
	case render3d.Excellent:
		return 0, 1
	case render3d.Limited:
		return 1, 1
	case render3d.Poor:
		return 1, 0
	default:
		return 0, 0
	}
}
