package menus

import (
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/internal/atmosphere"
	"path/filepath"
	"reflect"
	"runtime"
)

// Merge only explicitly accepted edits into the latest document. A later
// developer shortcut or a failed hardware selection cannot leak into this copy.
type pendingGraphics struct {
	syncChanged   bool
	ground, water configuration.SurfaceTuning
	port          *configuration.Config
	preset        bool
	displayPreferences
	gpu                                                                                          configuration.GraphicsDevice
	air                                                                                          atmosphere.Settings
	resolution, timing, backend, distance, show, output, pattern, profiles, weather, weatherMode bool
}

func (p *pendingGraphics) accept(g *graphicsOptions, old configuration.GraphicsDevice) bool {
	d, r, o := g.draft, g.draft.runtime, g.original.runtime
	if r.SimulationResolution != o.SimulationResolution || r.SimulationRenderScale != o.SimulationRenderScale {
		p.resolution = true
		p.runtime.SimulationResolution = r.SimulationResolution
		p.runtime.SimulationRenderScale = r.SimulationRenderScale
	}
	if r.PresentationMode != o.PresentationMode || r.PresentationFPS != o.PresentationFPS {
		p.timing = true
		p.runtime.PresentationMode = r.PresentationMode
		p.runtime.PresentationFPS = r.PresentationFPS
	}
	if g.choseRenderer {
		p.backend = true
		p.gpu.Parked = g.gpu.Parked
		p.gpu.OpenGL, p.gpu.Legacy = g.gpu.OpenGL, g.gpu.Legacy
		p.runtime.FloatingGeometry = r.FloatingGeometry
	}
	if r.Distance != o.Distance || g.gpu.MapTerrain != old.MapTerrain || g.gpu.MapObjects != old.MapObjects {
		p.distance = true
		p.runtime.Distance = r.Distance.Normalized()
		p.gpu.MapTerrain, p.gpu.MapObjects = g.gpu.MapTerrain, g.gpu.MapObjects
	}
	if d.meter != g.original.meter {
		p.show = true
		p.meter = d.meter
	}
	if runtime.GOOS == "windows" && g.windowChosen {
		// Preview may already have replaced the draft with a constrained
		// client rectangle. Only the user's list selection owns a preset.
		var selected configuration.Config
		selected.GPU.OpenGL = true
		if selected.SetWindowChoice(g.windowCursor) == nil {
			p.output = true
			p.window.mode = selected.WindowMode()
			if p.window.mode == configuration.Windowed {
				p.window.width, p.window.height = selected.WindowWidth, selected.WindowHeight
			}
		}
	} else if g.windowChosen && d.window != g.original.window {
		p.output = true
		p.window = d.window
	}
	if g.chosePattern {
		p.pattern = true
		p.gpu.PatternMotion = g.gpu.PatternMotion
	}
	if g.active && (g.preset || !reflect.DeepEqual(g.edit, g.start)) {
		snapshot := g.edit
		p.port = &snapshot
		p.preset = p.preset || g.preset
	}
	if g.page != 0 {
		a := g.air
		a.Force = g.opening.Force
		if a != g.opening {
			p.profiles = true
			p.air = a
		}
		w, was := g.gpu.Weather.Normalized(), old.Weather.Normalized()
		w.Force = was.Force
		if w != was {
			p.weather = true
			p.weatherMode = p.weatherMode || w.Mode != was.Mode
			p.gpu.Weather = w
			p.gpu.Weather.Force = ""
		}
	}
	if g.gpu.VSync != old.VSync || g.preset {
		p.syncChanged = true
		p.gpu.VSync = g.gpu.VSync
	}
	if g.preset {
		p.ground, p.water = g.edit.GroundDetail, g.edit.WaterDetail
	}
	switch g.page {
	case debugGround:
		p.ground = g.ground
	case debugWater:
		p.water = g.water
	}
	return p.syncChanged || p.ground.Mode != "" || p.water.Mode != "" || p.port != nil || p.resolution || p.timing || p.backend || p.distance || p.show || p.output || p.pattern || p.profiles || p.weather
}
func (p *pendingGraphics) save(o WindowOptions) error {
	dir := o.AppDirectory
	if o.graphicsStore != "" {
		dir = o.graphicsStore
	}
	d, err := configuration.LoadAt(filepath.Join(dir, configuration.Filename), o.InstallDirectory)
	if err != nil {
		return err
	}
	before := d.Config
	c := &d.Config
	if p.syncChanged {
		c.GPU.VSync = p.gpu.VSync
	}
	if p.ground.Mode != "" {
		c.GroundDetail = p.ground
	}
	if p.water.Mode != "" {
		c.WaterDetail = p.water
	}
	if v := p.port; v != nil {
		c.GraphicsMemory = v.GraphicsMemory
		c.ModernLongbow = v.ModernLongbow
		c.ModernVisibility = v.ModernVisibility
		c.SimplifiedFields = v.SimplifiedFields
		c.Runtime.GPSOverviewKeyboardDivisor = v.Runtime.GPSOverviewKeyboardDivisor
		c.Runtime.AvoidancePolicy = v.Runtime.AvoidancePolicy
		c.CareerEndPresentation = v.CareerEndPresentation
		c.LegacyCopyProtection = v.LegacyCopyProtection
		if p.preset {
			c.Atmosphere.Force = "Automatic"
		}
	}
	if p.resolution {
		c.Runtime.SimulationRenderScale = p.runtime.SimulationRenderScale
		c.Runtime.SimulationResolution = p.runtime.SimulationResolution
	}
	if p.timing {
		c.Runtime.PresentationMode = p.runtime.PresentationMode
		c.Runtime.PresentationFPS = p.runtime.PresentationFPS
	}
	if p.distance {
		c.Runtime.Distance = p.runtime.Distance
		c.GPU.MapTerrain, c.GPU.MapObjects = p.gpu.MapTerrain, p.gpu.MapObjects
	}
	if p.backend {
		c.GPU.Parked = p.gpu.Parked
		c.GPU.OpenGL, c.GPU.Legacy = p.gpu.OpenGL, p.gpu.Legacy
		c.Runtime.FloatingGeometry = p.runtime.FloatingGeometry
	}
	if p.show {
		c.DrawFPSCPU = p.meter
	}
	if p.output {
		c.SetWindowMode(p.window.mode)
		// A fullscreen-only change has no new windowed preference.
		if runtime.GOOS != "windows" || configuration.WindowPreset(p.window.width, p.window.height) {
			c.WindowWidth, c.WindowHeight = p.window.width, p.window.height
		}
	}
	if p.pattern {
		c.GPU.PatternMotion = p.gpu.PatternMotion
	}
	if p.profiles {
		force := c.Atmosphere.Force
		c.Atmosphere = p.air
		c.Atmosphere.Force = force
	}
	if p.weather {
		// Single-effect launchers may start in a different mode. Tuning
		// their gains must not silently change the ordinary game mode.
		mode := c.GPU.Weather.Normalized().Mode
		c.GPU.Weather = p.gpu.Weather
		if !p.weatherMode {
			c.GPU.Weather.Mode = mode
		}
	}
	if reflect.DeepEqual(before, *c) {
		return nil
	}
	return d.Save()
}
