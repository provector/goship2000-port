package configuration

import (
	"fmt"
	"gunship2000-assets/internal/distance"
)

// Only settings owned by the preset. Window, adapter, per-effect gains,
// profile tuning, inputs and diagnostics are independent personal preferences.
type GraphicsChoice struct {
	Parked                                         ExtendedDisplay
	Legacy                                         bool
	VSync                                          bool
	Ground, Water                                  SurfaceTuning
	Resolution                                     string
	Scale                                          int
	Timing                                         string
	FPS                                            int
	Distance                                       distance.Settings
	Floating, OpenGL, EntireTerrain, EntireObjects bool
	ModernVisibility, Simplified                   bool
	Pattern, Weather                               string
}
type GraphicsMemory struct {
	Selected string
	Personal GraphicsChoice
	// GL5h stores have no marker. Their Modern bundle selected Combined.
	ModernPattern string `json:"modern_pattern,omitempty"`
	ModernWeather string `json:"modern_weather,omitempty"`
}

func (c *Config) graphicsChoice() GraphicsChoice {
	r, g := c.Runtime, c.GPU
	ground, water := c.GroundDetail, c.WaterDetail
	if g.OpenGL && c.GraphicsMemory.Selected != "original" {
		mg, mw := ModernSurfaces()
		if ground.Mode == "" {
			ground = mg
		}
		if water.Mode == "" {
			water = mw
		}
	}
	return GraphicsChoice{g.Parked, g.Legacy, g.VSync, ground, water, r.SimulationResolution, r.SimulationRenderScale, r.PresentationMode, r.PresentationFPS, r.Distance, r.FloatingGeometry, g.OpenGL, g.MapTerrain, g.MapObjects, c.ModernVisibility, c.SimplifiedFields, PatternModes()[g.PatternIndex()], g.Weather.Normalized().Mode}
}
func ModernSurfaces() (SurfaceTuning, SurfaceTuning) {
	return SurfaceTuning{Mode: "Off", Percent: 100, Slopes: true}, SurfaceTuning{Mode: "Sunlit", Percent: 75, Motion: true}
}
func presetChoice(modern bool) GraphicsChoice {
	p := GraphicsChoice{Resolution: "320x200", Scale: 1, Timing: "stepped", FPS: 60, Distance: distance.Settings{DisableImproved: true}, Pattern: PatternModes()[0], Weather: "Original"}
	p.Ground = SurfaceTuning{Mode: "Original", Disabled: true, Percent: 100}
	p.Water = SurfaceTuning{Mode: "Original", Percent: 75}
	if modern {
		p.Ground, p.Water = ModernSurfaces()
		p.Resolution = "1600x1200"
		p.Timing = "smooth"
		p.Floating = true
		p.OpenGL = true
		p.EntireTerrain = true
		p.EntireObjects = true
		p.Distance = distance.Settings{Terrain: distance.Extreme, Objects: distance.Extreme, DisableObjectLOD: true, DisableVegetationLOD: true}
		p.ModernVisibility = true
		p.Weather = "Enhanced"
		p.Pattern = "Wind Cycle"
	}
	return p
}
func (c *Config) GraphicsPreset() string {
	s := c.GraphicsMemory.Selected
	want := presetChoice(s == "modern")
	// Missing groups in older presets mean inherited settings.
	if s == "original" && c.GroundDetail.Mode == "" {
		want.Ground = c.GroundDetail
	}
	if s == "original" && c.WaterDetail.Mode == "" {
		want.Water = c.WaterDetail
	}
	// Recognise saved Replica bundles without replacing the Custom slot.
	if s == "modern" && c.GraphicsMemory.ModernPattern == "" && c.GPU.PatternMotion == "Software Replica" {
		want.Pattern = c.GPU.PatternMotion
	}
	if s == "modern" && c.GraphicsMemory.ModernWeather == "" {
		want.Weather = "Combined"
	}
	if (s == "original" || s == "modern") && c.graphicsChoice() == want {
		return s
	}
	return "custom"
}
func (c *Config) ApplyGraphicsPreset(name string) error {
	if name != "original" && name != "modern" && name != "custom" {
		return fmt.Errorf("unknown graphics preset %q", name)
	}
	if c.GraphicsPreset() == "custom" {
		c.GraphicsMemory.Personal = c.graphicsChoice()
	}
	p := presetChoice(name == "modern")
	if name == "custom" {
		p = c.GraphicsMemory.Personal
	}
	r, g := &c.Runtime, &c.GPU
	r.SimulationResolution, r.SimulationRenderScale, r.PresentationMode, r.PresentationFPS = p.Resolution, p.Scale, p.Timing, p.FPS
	g.Parked = p.Parked
	g.Legacy = p.Legacy
	g.VSync, c.GroundDetail, c.WaterDetail = p.VSync, p.Ground, p.Water
	r.Distance, r.FloatingGeometry = p.Distance, p.Floating
	g.OpenGL, g.MapTerrain, g.MapObjects, g.PatternMotion = p.OpenGL, p.EntireTerrain, p.EntireObjects, p.Pattern
	g.Weather = g.Weather.Normalized()
	g.Weather.Mode = p.Weather
	g.Weather.Force = "Automatic"
	c.ModernVisibility, c.SimplifiedFields = p.ModernVisibility, p.Simplified
	c.Atmosphere.Force = "Automatic"
	c.GraphicsMemory.Selected = name
	if name == "modern" {
		c.GraphicsMemory.ModernWeather = p.Weather
		c.GraphicsMemory.ModernPattern = p.Pattern
	}
	return nil
}
func (c *Config) ApplyGamePreset(name string) error {
	if name != "modern" && name != "original" {
		return fmt.Errorf("unknown game preset %q", name)
	}
	if err := c.ApplyGraphicsPreset(name); err != nil {
		return err
	}
	return c.ApplyPortPreset(name)
}
