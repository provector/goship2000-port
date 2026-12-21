package configuration

import (
	"fmt"
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
	"slices"
)

const (
	Integer        = "Integer"
	Floating       = "Floating"
	OpenGL         = "OpenGL" // pre-variant selector, accepted as Enhanced
	OpenGLLegacy   = "OpenGL (Legacy)"
	OpenGLEnhanced = "OpenGL (Enhanced)"
)

func Renderers() []string { return []string{Integer, Floating, OpenGLLegacy, OpenGLEnhanced} }

// Renderer is derived from the two existing preferences. OpenGL keeps the
// last software choice for cockpit views, fallback and old configurations.
func (g GraphicsDevice) Renderer(r RuntimeOptions) string {
	if g.OpenGL {
		if g.Legacy {
			return OpenGLLegacy
		}
		return OpenGLEnhanced
	}
	if r.FloatingGeometry {
		return Floating
	}
	return Integer
}

func (g *GraphicsDevice) Select(r *RuntimeOptions, name string) error {
	switch name {
	case Integer, Floating:
		if g.OpenGL {
			g.Parked = ExtendedDisplay{}
			if r.PresentationFPS > 60 || r.PresentationFPS == 30 {
				g.Parked.FPS = r.PresentationFPS
				r.PresentationFPS = 60
			}
			if ExtendedSize(r.SimulationResolution) {
				g.Parked.Resolution = r.SimulationResolution
				r.SimulationResolution = "1600x1200"
			}
		}
		g.OpenGL, g.Legacy = false, false
		r.FloatingGeometry = name == Floating
	case OpenGL, OpenGLLegacy, OpenGLEnhanced:
		if !g.OpenGL {
			if ExtendedSize(g.Parked.Resolution) {
				r.SimulationResolution = g.Parked.Resolution
			}
			switch g.Parked.FPS {
			case 30, 120, 144, 240:
				r.PresentationFPS = g.Parked.FPS
				r.PresentationMode = "smooth"
			}
			g.Parked = ExtendedDisplay{}
		}
		g.OpenGL = true
		g.Legacy = name == OpenGLLegacy
	default:
		return fmt.Errorf("unknown renderer %q", name)
	}
	return nil
}
func (g *GraphicsDevice) Cycle(r *RuntimeOptions, d int) {
	choices := Renderers()
	i := slices.Index(choices, g.Renderer(*r))
	_ = g.Select(r, choices[(i+d+len(choices))%len(choices)])
}

func SoftwareDistance(d distance.Settings, floating bool) distance.Settings {
	if !floating {
		d.Terrain, d.Objects = 0, 0
	}
	return d
}
func (g GraphicsDevice) DisplayDistance(r RuntimeOptions) distance.Settings {
	return SoftwareDistance(g.Levels(r.Distance), g.OpenGL || r.FloatingGeometry)
}

// Keep OpenGL-only selections out of RuntimeOptions and recorded inputs.
// The underlying distances are always valid software choices.
// PatternMotion is display-only and never enters a logical input or recording.
func PatternModes() []string {
	return []string{"Software Replica", "Wind Cycle"}
}
func (g GraphicsDevice) PatternIndex() int {
	if g.PatternMotion == "" || g.PatternMotion == "Wind Cycle" {
		return 1
	}
	// Keep the historical fallback for retired experimental names.
	return 0
}

// Park only choices that cannot be offered in the software menus.
type ExtendedDisplay struct {
	Resolution string
	FPS        int
}
type GraphicsDevice struct {
	Parked ExtendedDisplay `json:"parked_gl"`

	Legacy        bool               `json:"legacy_gl"`
	VSync         bool               `json:"vsync"`
	Weather       atmosphere.Weather `json:"weather,omitzero"`
	PatternMotion string             `json:"pattern_motion,omitempty"`
	OpenGL        bool               `json:"opengl"`
	Adapter       string             `json:"adapter,omitempty"`
	// Explicit false replaces a previously saved Entire Map in the merged store.
	MapTerrain bool `json:"entire_terrain"`
	MapObjects bool `json:"entire_objects"`
}

func (g GraphicsDevice) Limit() int {
	if g.OpenGL {
		return distance.Extreme + 1
	}
	return distance.Extreme
}

func (g GraphicsDevice) Levels(d distance.Settings) distance.Settings {
	d = d.Normalized()
	if g.OpenGL && g.MapTerrain {
		d.Terrain = g.Limit()
		if g.MapObjects {
			d.Objects = g.Limit()
		}
	}
	return d
}

func (g *GraphicsDevice) Adjust(d *distance.Settings, objects bool, delta int) {
	if !g.OpenGL {
		before := *d
		d.Adjust(objects, delta)
		if *d != before {
			g.MapObjects = false
			if !objects {
				g.MapTerrain = false
			}
		}
		return
	}
	a := g.Levels(*d)
	if objects {
		a.Objects = max(0, min(a.Terrain, a.Objects+delta))
	} else {
		a.Terrain = max(0, min(g.Limit(), a.Terrain+delta))
		a.Objects = min(a.Objects, a.Terrain)
	}
	g.MapTerrain, g.MapObjects = a.Terrain > distance.Extreme, a.Objects > distance.Extreme
	d.Terrain, d.Objects = min(distance.Extreme, a.Terrain), min(distance.Extreme, a.Objects)
}

// RendererLabel is presentation text. Persistence continues to use the
// existing backend and precision switches.
func RendererLabel(v string) string {
	if v == OpenGL {
		return OpenGLEnhanced
	}
	if v == OpenGLLegacy || v == OpenGLEnhanced {
		return v
	}
	return v + " (Software)"
}

// WorldOptions is a display-only copy. Legacy cannot erase an Enhanced
// profile, including a manual weather preview or its individual gains.
func (g GraphicsDevice) WorldOptions() GraphicsDevice {
	if g.OpenGL && g.Legacy {
		g.PatternMotion = "Software Replica"
		g.Weather = atmosphere.Original()
	}
	return g
}
