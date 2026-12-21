package atmosphere

import "slices"

// Force is a session override. Only presentation choices enter the player store.
type Weather struct {
	// Signed points relative to 50%. Missing data is neutral and -50 is mute.
	RainTrim  int    `json:"rain_trim,omitempty"`
	Mode      string `json:"mode"`
	Intensity int    `json:"intensity"`
	Density   int    `json:"density"`
	Wind      int    `json:"wind"`
	Speed     int    `json:"speed"`
	// GL5e's physical gains are the migration seed for every unset effect.
	Profiles [7]effectProfile `json:"profiles,omitzero"`
	Force    string           `json:"-"`
}

var Modes = []string{"Original", "Enhanced", "Combined"}
var Effects = []string{"Automatic", "Clear", "Rain", "Storm", "Fog", "Sandstorm", "Snow", "Blizzard", "Aurora"}

func Original() Weather {
	return Weather{Mode: "Original", Intensity: 200, Density: 200, Wind: 160, Speed: 160, Force: "Automatic"}
}

// ModernWeather seeds fresh profiles. Original stays available to
// historical playback controls and the Original preset.
func ModernWeather() Weather {
	w := Original()
	w.Mode = "Enhanced"
	return w
}
func (w Weather) Normalized() Weather {
	if w == (Weather{}) {
		return Original()
	}
	if !slices.Contains(Modes, w.Mode) {
		w.Mode = Modes[0]
	}
	if !slices.Contains(Effects, w.Force) {
		w.Force = Effects[0]
	}
	d := Original()
	if w.RainTrim < -50 || w.RainTrim > 50 {
		w.RainTrim = 0
	}
	w.Intensity = validGain(w.Intensity, 0, d.Intensity)
	w.Density = validGain(w.Density, 1, d.Density)
	w.Wind = validGain(w.Wind, 2, d.Wind)
	w.Speed = validGain(w.Speed, 3, d.Speed)
	return w
}

// Player stores continue to hold physical gains in GL5c units. Only
// slider coordinates change. Old custom gains remain exact until edited.
func WeatherGain(channel, level int) int {
	level = min(100, max(0, level))
	// The lower half reaches the old 20% defaults. Round to the
	// nearest physical unit, keeping the previous maxima.
	if channel >= 2 {
		return (level*16 + 2) / 5
	}
	if level <= 50 {
		return 4 * level
	}
	return 200 + ((level-50)*16+2)/5
}
func WeatherPercent(channel, value int) float64 {
	level := float64(value) * 5 / 16
	if channel < 2 {
		if value <= 200 {
			level = float64(value) / 4
		} else {
			level = 50 + float64(value-200)*5/16
		}
	}
	nearest := int(level + .5)
	if WeatherGain(channel, nearest) == value {
		return float64(nearest)
	}
	return level
}
func validGain(v, i, fallback int) int {
	if v < 0 || v > WeatherGain(i, 100) {
		return fallback
	}
	return v
}

// Profile slots follow the existing shader effect IDs starting at Rain.
// Value copies keep an unconfirmed draft isolated from the saved preferences.
type effectProfile struct {
	Set   bool   `json:"set"`
	Gains [4]int `json:"gains"`
}

func (w Weather) Gains(effect string) [4]int {
	v := [4]int{w.Intensity, w.Density, w.Wind, w.Speed}
	if i := slices.Index(Effects, effect) - 2; i >= 0 && w.Profiles[i].Set {
		v = w.Profiles[i].Gains
	}
	defaults := [4]int{200, 200, 160, 160}
	for k := range v {
		v[k] = validGain(v[k], k, defaults[k])
	}
	return v
}

func (w *Weather) SetGains(effect string, values [4]int) {
	if i := slices.Index(Effects, effect) - 2; i >= 0 {
		w.Profiles[i] = effectProfile{Set: true, Gains: values}
	}
}

func (w *Weather) StepGain(effect string, channel, delta int) {
	a := w.Gains(effect)
	v := WeatherPercent(channel, a[channel])
	level := int(v)
	if delta < 0 && v > float64(level) {
		level++
	}
	a[channel] = WeatherGain(channel, level+delta)
	w.SetGains(effect, a)
}
