package menus

import (
	"fmt"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/internal/atmosphere"
	"slices"
	"time"
)

const (
	debugRoot = 1 + iota
	debugAir
	debugWeather
	debugGround = portPage + 1
	debugWater  = portPage + 2
)

type debugOptions struct {
	surfacePreview
	weatherPreview                        time.Time
	page                                  int
	initialVisibility                     render3d.Visibility
	missionVisibility, forecastVisibility render3d.Visibility
	category, combinedEffect              string

	fallback     bool
	opening, air atmosphere.Settings
}

func (g *graphicsOptions) openDebug(c *FrontEnd) {
	g.row = 0
	g.debugOptions = debugOptions{page: debugRoot, opening: c.Atmosphere, air: c.Atmosphere.Normalized()}
	if engine, p := graphicsScene(c); p != nil {
		g.missionVisibility = p.visibility
		if g.gpu.OpenGL {
			g.missionVisibility = p.descriptor()
			g.forecastVisibility = p.forecast.visibility
			if engine.Mission != nil && p.Initialized != nil {
				w := atmosphere.Original()
				w.Mode = "Combined"
				g.combinedEffect = p.weatherLayer(engine.Mission.Data, w, p.Scene.Environment).effect

			}
		}
		if p.Initialized != nil {
			g.category = "Clear"
			if p.Initialized.Switches&0x100 != 0 {
				g.category = "Reduced"
				if g.gpu.OpenGL && p.modernAir {
					g.fallback = true
				}
			}
		}
	}
	g.gpu.Weather = g.gpu.Weather.Normalized()
}
func (g *graphicsOptions) previewAir(c *FrontEnd, a atmosphere.Settings) {
	if c == nil {
		return
	}
	g.previewPort(c)
	c.Atmosphere = a
	engine, p := graphicsScene(c)
	if p != nil {
		engine.Atmosphere = a
		p.atmosphere = a
		p.Dirty = true
	}
	g.dirty = true
}

// During a held flight the mission descriptor is immutable. Derive the
// edit target on every use so it cannot diverge from Force Visibility.
func (g *graphicsOptions) airIndex() int {
	if g.air.Force == "Automatic" {
		v := g.missionVisibility
		if mode := g.gpu.Weather.Mode; g.forecastVisibility != 0 && (mode == "Enhanced" || mode == "Combined") {
			v = g.forecastVisibility
		}
		if !v.Attenuates() {
			return -1
		}
		return int(v) - 1
	}
	return slices.Index(atmosphere.Names[:], g.air.Force)
}

// The scene is held while this menu is open. An overlapping native
// shower selects Rain. Fog remains independently adjustable via Force.
func (g *graphicsOptions) weatherEffect() string {
	w := g.gpu.Weather
	switch w.Force {
	case "Clear":
		return ""
	case "", "Automatic":
		if w.Mode == "Combined" || w.Mode == "Enhanced" {
			return g.combinedEffect
		}

		return ""
	default:
		return w.Force
	}
}

func (g *graphicsOptions) debugRows() ([]string, []string, []int) {
	switch g.page {
	case debugGround, debugWater:
		return g.surfaceRows()
	case portPage:
		return g.portRows()
	case debugAir:
		const selector = "FORCE VIS (TEMP)"
		index := g.airIndex()
		if index < 0 {
			// Only the selector participates in navigation without a descriptor.
			name := g.category
			if name == "" {
				name = "Unknown"
			}
			if g.fallback {
				return []string{selector}, []string{"Auto Reduced: Limited"}, []int{-1}
			}
			return []string{selector}, []string{"Automatic (" + name + ")"}, []int{-1}
		}
		desc := g.air.Force
		if desc == "Automatic" {
			desc += " (" + atmosphere.Names[index] + ")"
		}
		p := g.air.Independent()[index]
		start, full := p.DistanceLabels()
		return []string{selector, "FADE START", "FULL FADE", "MAX ATTENUATION", "FADE CURVE", "RESET PROFILE", "RESET ALL"},
			[]string{desc, start, full, fmt.Sprintf("%g%%", p.Maximum), p.Curve, "ENTER", "ENTER"},
			[]int{-1, p.Level(0), p.Level(1), p.Level(2), -1, -1, -1}
	case debugWeather:
		w := g.gpu.Weather.Normalized()
		effect := g.weatherEffect()
		if effect == "" {
			return []string{"WEATHER RENDERER", "FORCE (TEMP)"}, []string{w.Mode, w.Force}, []int{-1, -1}
		}
		name := w.Force
		if name == "Automatic" {
			name = "Auto (" + effect + ")"
		}
		a := w.Gains(effect)
		nums := []int{-1, -1, a[0], a[1], a[2], a[3], 50 + w.RainTrim, -1}
		vals := []string{w.Mode, name, "", "", "", "", fmt.Sprintf("%d%%", 50+w.RainTrim), "ENTER"}
		for i := 2; i <= 5; i++ {
			value := atmosphere.WeatherPercent(i-2, nums[i])
			nums[i] = int(value + .5)
			vals[i] = fmt.Sprintf("%d%%", nums[i])
		}
		return []string{"WEATHER RENDERER", "FORCE (TEMP)", "INTENSITY", "DENSITY", "WIND INFLUENCE", "MOTION SPEED", "RAIN AMBIENCE", "RESET DEFAULTS"}, vals, nums
	}
	pattern, weather := "OpenGL only", "OpenGL only"
	if g.gpu.OpenGL {
		pattern = configuration.PatternModes()[g.gpu.PatternIndex()]
		weather = "ENTER"
	}
	return []string{"MEMORY PATTERN", "ATMOSPHERIC VIS.", "WEATHER EFFECTS", "RESET DEFAULTS", "LONGBOW COCKPIT", "GROUND DETAIL", "WATER DETAIL", "BACK"}, []string{pattern, "ENTER", weather, "ENTER", label(g.edit.ModernLongbow), "ENTER", "ENTER", "APPLY"}, []int{-1, -1, -1, -1, -1, -1, -1, -1}
}
func cycleText(a []string, v string, d int) string {
	return a[(max(0, slices.Index(a, v))+len(a)+d)%len(a)]
}
func (g *graphicsOptions) debugAdjust(d int) {
	switch g.page {
	case debugGround, debugWater:
		g.adjustSurface(d)
	case portPage:
		g.portAdjust(d)
	case debugRoot:
		if g.row == 4 {
			g.edit.ModernLongbow = !g.edit.ModernLongbow
		}
		if g.row == 0 && g.gpu.OpenGL {
			g.gpu.PatternMotion = cycleText(configuration.PatternModes(), configuration.PatternModes()[g.gpu.PatternIndex()], d)
			g.chosePattern = true
		}
	case debugAir:
		if g.row == 0 {
			g.air.Force = cycleText([]string{"Automatic", "Excellent", "Good", "Limited", "Poor"}, g.air.Force, d)
			return
		}
		index := g.airIndex()
		if index < 0 {
			return
		}
		a := g.air.Independent()
		p := &a[index]
		switch g.row {
		case 1, 2, 3:
			i := g.row - 1
			p.SetLevel(i, p.Level(i)+d)
		case 4:
			p.Curve = cycleText(atmosphere.Curves[:], p.Curve, d)
		default:
			return
		}
		g.air.Profiles = a
	case debugWeather:
		w := &g.gpu.Weather
		switch g.row {
		case 0:
			w.Mode = cycleText(atmosphere.Modes, w.Mode, d)
		case 1:
			w.Force = cycleText(atmosphere.Effects, w.Force, d)
		case 6:
			w.RainTrim = min(50, max(-50, w.RainTrim+d))
		case 2, 3, 4, 5:
			if effect := g.weatherEffect(); effect != "" {
				w.StepGain(effect, g.row-2, d)
			}
		}
	}
}

// A submenu action consumes Enter. Any other row accepts the complete draft.
func (g *graphicsOptions) debugAction() bool {
	switch g.page {
	case debugGround, debugWater:
		labels, _, _ := g.surfaceRows()
		if g.row != len(labels)-1 {
			return false
		}
		if g.page == debugGround {
			g.ground = surfaceDefaults(false, true)
		} else {
			g.water = surfaceDefaults(true, true)
		}
		g.surfacePreview.original = false
	case debugRoot:
		switch g.row {
		case 6:
			g.page = debugWater
			g.row = 0
		case 5:
			g.page = debugGround
			g.row = 0
		case 1:
			g.page = debugAir
			g.row = 0
		case 2:
			if g.gpu.OpenGL {
				g.page = debugWeather
				g.weatherPreview = time.Now()
				g.row = 0
			}
		case 3:
			g.air = atmosphere.Defaults()
			if g.gpu.OpenGL {
				g.gpu.Weather = atmosphere.ModernWeather()
				g.gpu.PatternMotion = configuration.PatternModes()[configuration.GraphicsDevice{}.PatternIndex()]
				g.chosePattern = true
			}
		default:
			return false
		}
	case debugAir:
		switch g.row {
		case 5:
			if i := g.airIndex(); i >= 0 {
				g.air.Profiles = g.air.Independent()
				g.air.Profiles[i] = atmosphere.Trials()[i]
			}
		case 6:
			force := g.air.Force
			g.air = atmosphere.Defaults()
			g.air.Force = force
		default:
			return false
		}
	case debugWeather:
		if g.row != 7 {
			return false
		}
		if effect := g.weatherEffect(); effect != "" {
			g.gpu.Weather.SetGains(effect, atmosphere.Original().Gains(effect))
			g.gpu.Weather.RainTrim = 0
		}
	default:
		// Port Settings has no nested action. Let Enter confirm the draft.
		return false
	}
	return true
}
