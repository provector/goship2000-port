//go:build !headless

package menus

import (
	"fmt"
	"github.com/ebitengine/purego"
	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/cockpit"
	"gunship2000-assets/game/configuration"
	gl "gunship2000-assets/game/glterrain"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
	"image"

	"log/slog"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// One owner per window/context. The software texture, cockpit and logical
// scene never borrow our color attachment or any of the instance buffers.
type worldDisplay struct {
	surfacePreview
	rain                         float32
	viewer                       *FrontEnd
	pointer                      bool
	point                        *pointWindow
	options                      *graphicsOptions
	layer                        gl.Layer
	panel                        *gl.Target
	mainPass, secondaryPass      gl.Batch
	last                         gl.ActorCounts
	device                       *gl.Device
	target                       *gl.Target
	terrain                      *gl.Terrain
	session                      *RenderingPreview
	failed, cpu, timing, preview bool
	opening                      *gl.Target
	milliseconds                 float64
	vendor, renderer, version    string
	sample                       gpuSample
}

func (w *worldDisplay) start(g configuration.GraphicsDevice) {
	get := rl.GetProcAddress("glGetString")
	if get != nil {
		var read func(uint32) string
		purego.RegisterFunc(&read, uintptr(get))
		w.vendor, w.renderer, w.version = read(0x1f00), read(0x1f01), read(0x1f02)
	}
	name := strings.ToLower(w.renderer)
	cpu := strings.Contains(name, "llvmpipe") || strings.Contains(name, "softpipe") || strings.Contains(name, "swrast") || strings.Contains(name, "software rasterizer") || strings.Contains(name, "swiftshader")
	slog.Info("graphics context", "preference", g.Adapter, "vendor", w.vendor, "device", w.renderer, "version", w.version, "softwareGL", cpu, "requestedGL", g.OpenGL)
	fmt.Printf("GL5 requested=%+v vendor=%s renderer=%s version=%s softwareGL=%v\n", g, w.vendor, w.renderer, w.version, cpu)
	w.cpu = cpu
	if g.OpenGL {
		if err := w.ensure(); err != nil {
			w.fallback(err)
		}
	}
}
func (w *worldDisplay) ensure() error {
	if w.device != nil {
		return nil
	}
	if w.cpu || w.version == "" {
		return fmt.Errorf("unavailable hardware context %s", w.renderer)
	}
	d, e := gl.Open(func(name string) unsafe.Pointer { return rl.GetProcAddress(name) })
	if e != nil {
		return e
	}
	w.device = d
	w.failed = false
	return nil
}

// Retain the opening attachment through any number of intermediate
// previews. A cancellation can select it again without allocating.
func (w *worldDisplay) finishPreview() {
	w.preview = false
	if w.opening != nil {
		w.opening.Close()
		w.opening = nil
	}
}
func (w *worldDisplay) candidate(c *FrontEnd, g configuration.GraphicsDevice) (rl.Texture2D, error) {
	var empty rl.Texture2D
	w.preview = true
	if !g.OpenGL {
		return empty, nil
	}
	if err := w.ensure(); err != nil {
		return empty, err
	}
	engine, p := graphicsScene(c)
	if p == nil {
		return empty, fmt.Errorf("scene unavailable")
	}
	if err := w.resize(p.Scene.Dimensions()); err != nil {
		return empty, err
	}
	return w.frame(engine, g)
}

func (w *worldDisplay) unload() {
	w.finishPreview()
	if w.panel != nil {
		w.panel.Close()
		w.panel = nil
	}
	w.layer.Panel = nil
	if w.target != nil {
		w.target.Close()
		w.target = nil
	}
	if w.device != nil {
		w.device.Unload()
	}
	w.session = nil
	w.terrain = nil
}
func (w *worldDisplay) close() {
	w.unload()
	if w.device != nil {
		w.device.Close()
		w.device = nil
	}
	w.sample.close()
}
func (w *worldDisplay) fallback(e error) {
	slog.Warn("GL5 falling back to software", "reason", e)
	fmt.Printf("GL5 fallback to Software: %v\n", e)
	w.failed = true
	w.unload()
	if w.device != nil {
		w.device.Close()
		w.device = nil
	}
}
func (w *worldDisplay) resize(x, y int) error {
	if w.device == nil || w.target != nil && int(w.target.W) == x && int(w.target.H) == y {
		return nil
	}
	if w.opening != nil && int(w.opening.W) == x && int(w.opening.H) == y {
		if w.target != nil {
			w.target.Close()
		}
		w.target, w.opening = w.opening, nil
		return nil
	}
	next, e := w.device.FlightTarget(x, y)
	if e != nil {
		return e
	}
	if w.target != nil {
		if w.preview && w.opening == nil {
			w.opening = w.target
		} else {
			w.target.Close()
		}
	}
	w.target = next
	return nil
}

// Reverse tactical keeps the eye at least 64 units above the ground.
// For infantry, aim the GL display copy at the stable model envelope
// after interpolation. Leave tracking, the listener and saved poses alone.
func (p *RenderingPreview) frameInfantry(s *render3d.Scene) {
	c := p.ViewControls
	if c == nil || c.Mode != 10 || p.Cockpit.CameraMode != 10 || c.TrackedID == "" || p.Inspection {
		return
	}
	for _, u := range s.Instances {
		if u.ID != c.TrackedID {
			continue
		}
		// Deployed infantry squads (open and covered) and the portable SAM team.
		if (u.ModelID != 34 && u.ModelID != 42 && u.ModelID != 209) || u.GeometryID != "" || u.Impact || u.Explosion {
			return
		}
		a := p.Renderer.Assets
		if u.ModelID >= len(a.Models) {
			return
		}
		g := a.Geometries[a.Models[u.ModelID]]
		if g == nil {
			return
		}
		var top int16
		for _, v := range g.Vertices {
			top = max(top, v[1])
		}
		if top <= 0 {
			return
		}
		f, eye := s.InstanceFractions[u.ID].Position, s.CameraFraction
		x := float64(u.H0) - float64(s.Camera.H0) + f[0] - eye.Position[0]
		y := float64(int16(u.Height)) - float64(int16(s.Camera.Height)) + f[1] - eye.Position[1] + float64(top)/2
		z := float64(u.H1) - float64(s.Camera.H1) + f[2] - eye.Position[2]
		const unit = 2 * math.Pi / 65536
		sn, cs := math.Sincos((float64(s.Camera.Angles[1]) + eye.Angles[1]) * unit)
		forward := z*cs - x*sn
		if forward <= 0 {
			return
		}
		lens := render3d.TerrainCamera(*s, 0)
		// The original projection halves vertical camera space, and the
		// horizon need not lie at the middle of the visible picture.
		offset := float64(lens.Bounds.Top + lens.Bounds.Bottom + 1 - 2*lens.Center.Y)
		angle := (math.Atan2(y, forward) + math.Atan2(offset, lens.Focal[1])) / unit
		s.Camera.Angles[0] = uint16(int(math.Round(angle)))
		s.CameraFraction.Angles[0] = angle - math.Round(angle)
		return
	}
}

func flightScene(c *FrontEnd) bool {
	if c == nil || c.Rendering == nil || c.missionSaveError != nil {
		return false
	}
	if c.Screen != ScreenScene && !(c.Screen == ScreenQuit && c.previousScreen == ScreenScene) {
		return false
	}
	p := c.Rendering
	return p.GPS == nil && p.Error == nil && p.PaletteState != nil && p.Flight != nil && !p.Inspection && p.Initialized != nil
}

func (layer artisticLayer) displayPalette(palette *render3d.PaletteState, environment *render3d.EnvironmentState) *render3d.PaletteState {
	// The native Antarctic DAC pulse still drives Original and Blizzard.
	// Read the cycling bank privately for snow without advancing the compass.
	if layer.effect == "Snow" && environment != nil && environment.Prefix == "ANTC" && environment.PulseVisible {
		quiet := *palette
		quiet.PublishWeather(nil)
		palette = &quiet
	}
	return palette
}

func (w *worldDisplay) frame(c *FrontEnd, g configuration.GraphicsDevice) (rl.Texture2D, error) {
	var empty rl.Texture2D
	if w.device == nil || !g.OpenGL || !flightScene(c) || c.crash != nil && !w.captureCrash(c) {
		return empty, nil
	}
	p := c.Rendering
	if err := p.commitReferenceFrame(c.Office.Assets.Cockpit); err != nil {
		return empty, err
	}
	var s render3d.Scene
	var in cockpit.Inputs
	var visual render3d.VisualState
	if w.framed(p) {
		s, visual = w.viewer.Viewer.displayScene(p)
	} else {
		s, in, visual, _ = p.displaySnapshot()
		p.frameInfantry(&s)
	}
	// Hardware depth clips skids that the legacy painter keeps visible.
	// Correct only the submitted display copy, including the MFD source.
	s, _ = p.supportFlight(s, false)
	if s.Environment != nil {
		in.HeadingPerturbation = s.Environment.CompassShown
	}
	rl.DrawRenderBatchActive()
	defer rl.Viewport(0, 0, int32(rl.GetRenderWidth()), int32(rl.GetRenderHeight()))
	d := w.device
	if w.session != p || w.terrain == nil || w.terrain.Stats.World != s.World {
		b := p.Renderer.Assets
		if b.Worlds[s.World] == nil {
			return empty, fmt.Errorf("world %s unavailable", s.World)
		}
		if e := d.Patterns(b.TerrainFeedback); e != nil {
			return empty, e
		}
		mesh := gl.BuildStatic(b, s)
		if e := d.Upload(mesh); e != nil {
			return empty, e
		}
		w.session = p
		w.terrain = mesh
		slog.Info("GL5 flight", "world", s.World, "resident", mesh.Stats.Scenery, "mission", mesh.Stats.Structures)
		fmt.Printf("GL5 OpenGL world=%s attachments=%d mission=%d remaps=%d unsupported=%d\n", s.World, mesh.Stats.Scenery, mesh.Stats.Structures, mesh.Stats.Feedback, mesh.Stats.Unsupported)
	}
	x, y := s.Dimensions()
	if err := w.resize(x, y); err != nil {
		return empty, err
	}
	pref := g.Levels(p.distance)
	g = g.WorldOptions()
	weather := g.Weather.Normalized()
	var layer artisticLayer
	if c.Mission != nil {
		layer = p.weatherLayer(c.Mission.Data, weather, s.Environment)
		if layer.effect != "" {
			weather.Force = layer.effect
		}
	}

	palette := p.PaletteState
	vis := p.glVisibility(weather.Mode)
	if g.Legacy {
		vis = 0
	}
	speed, heading := publishedWind(c)
	generated := p.generatedMode(weather.Mode)
	if generated {
		speed = p.forecast.windKnots
		if env := p.forecastEnvironment(s.Environment); env != s.Environment {
			s.Environment = env
			copyPalette := *palette
			copyPalette.PublishWeather(env)
			palette = &copyPalette
		}
	}
	palette = layer.displayPalette(palette, s.Environment)
	pal := p.coloursFor(s, palette, generated)
	if r := p.Flight; r.TerminalPresentation.Active && len(r.terminalRGB6) == 768 {
		pal = (world.Palette{RGB6: r.terminalRGB6}).Colours()
	}
	p.Palette = pal
	d.Lighting(pal, vis, p.atmosphere, pref.Terrain)
	a := w.terrain.PrepareWorld(s, pref.Terrain, pref.Objects, x, y)
	w.terrain.Actors(&a, p.Renderer, &s, &visual)
	w.last = a.Dynamic
	a.Simplified = !g.Legacy && c.SimplifiedFields
	applyPattern(&a, c, g.PatternIndex(), visual.Phase)

	tick := float64(p.Visual.Phase)
	if p.presentation.mode == "smooth" && !p.Inspection {
		tick += float64(p.visualTime) / float64(time.Second)
	}
	surfaceTick := tick
	// This local preview offset is never published back to the simulation.
	if m := w.options; m != nil && m.page == debugWeather && !m.weatherPreview.IsZero() {
		tick += time.Since(m.weatherPreview).Seconds() * 12
	}
	a.Weather(weather, false, tick, speed, heading)
	if !g.Legacy && !w.framed(p) {
		view := w.surfacePreview
		if m := w.options; m != nil && (m.surfacePage() || m.preset) {
			view = m.surfacePreview
		}
		if !view.original {
			// HUDScale carries interpolated radar altitude, never the observer altitude.
			hour := 12
			if c.Mission != nil && c.Mission.Data != nil {
				hour = int(c.Mission.Data.Conditions.Hour)
			}
			a.Surfaces(view.ground, view.water, int(in.HUDScale), surfaceTick, speed, heading, hour, s.PaletteBank)
		}
	}
	a.ModulateWeather(layer.weight, layer.fall, layer.cool)
	w.rain = 0
	if layer.effect == "Sandstorm" {
		ground, err := p.Renderer.Assets.TerrainHeight(s.World, world.QueryPose{H0: s.Camera.H0, H1: s.Camera.H1, Height: 32767})
		if err == nil {
			a.LocalDust(int(int16(s.Camera.Height)) - int(ground))
		}
	}
	if layer.effect == "Storm" || layer.effect == "Rain" {
		gain := weather.Gains(layer.effect)
		if gain[1] > 0 {
			w.rain = layer.weight * float32(gain[0]) / 200
			if layer.effect == "Storm" {
				w.rain *= 1.45
				if len(s.World) >= 4 && s.World[:4] == "PHIL" {
					a.SkyLight(stormLight(c.Mission.Data, missionPhase(p.Flight.Steps, p.Flight.ElapsedDA)))
				}
			}
		}
	}
	// Preserve the historical pre-mix cap at the middle slider stop.
	w.rain = min(w.rain, 2) * float32(50+weather.RainTrim) / 50
	if layer.underFog {
		a.GroundFog(weather)
	}
	w.mainPass = a
	w.secondaryPass = gl.Batch{}
	var err error
	draw := func() {
		w.target.Draw(a, 0)
		err = w.compose(c, s, in, g.PatternIndex())
	}
	if w.timing {
		w.milliseconds = d.Measure(draw)
	} else {
		draw()
		// Without a timer query the Windows driver can defer work until
		// swap, adding a stall on simulation updates. Submit the completed
		// offscreen passes before the window blit, without waiting for them.
		if runtime.GOOS == "windows" {
			d.Flush()
		}
	}
	if err != nil {
		return empty, err
	}
	if e := d.Check(); e != nil {
		return empty, e
	}
	if q := c.crash; q != nil {
		// CPU pacing, the rough-contact restore dialog and quit background share
		// this bounded archive. Capture each unique terminal picture only once.
		i := int(p.Flight.TerminalPresentation.Frames) - 1
		q.frames[i] = &image.RGBA{Pix: w.target.Pixels(), Stride: 4 * x, Rect: image.Rect(0, 0, x, y)}
		q.hardware = true
		return empty, nil
	}
	return rl.Texture2D{ID: w.target.Texture(), Width: int32(x), Height: int32(y), Mipmaps: 1, Format: rl.UncompressedR8g8b8a8}, nil
}

// At most one asynchronous driver sample. Only the timer callback touches
// the optional management library. Never dispatch GL, gameplay or frame work.
type usageReading struct {
	percent      int
	whole, valid bool
	stamp        time.Time
}

func measured(value int, whole bool) usageReading {
	return usageReading{value, whole, value >= 0 && value <= 100, time.Now()}
}
func (u usageReading) label(now time.Time) string {
	if !u.valid || now.Sub(u.stamp) > 2500*time.Millisecond {
		return " N/A"
	}
	if u.whole {
		return fmt.Sprintf("* %d%%", u.percent)
	}
	return fmt.Sprintf(" %d%%", u.percent)
}

type gpuSample struct {
	next    time.Time
	busy    bool
	result  chan usageReading
	value   usageReading
	started bool
	read    func() usageReading
	release func()
	pending sync.WaitGroup
}

func (s *gpuSample) text(vendor, name string) string {
	now := time.Now()
	if s.result == nil {
		s.result = make(chan usageReading, 1)
	}
	select {
	case n := <-s.result:
		s.busy = false
		s.value = n
		s.next = now.Add(time.Second)
	default:
	}
	if !s.busy && !now.Before(s.next) {
		s.busy = true
		s.pending.Add(1)
		time.AfterFunc(0, func() {
			defer s.pending.Done()
			if !s.started {
				s.read, s.release = gpuReader(vendor, name)
				s.started = true
			}
			var n usageReading
			if s.read != nil {
				n = s.read()
			}
			s.result <- n
		})
	}
	return s.value.label(now)
}
func (s *gpuSample) close() {
	s.pending.Wait()
	if s.release != nil {
		s.release()
		s.release = nil
	}
}

func (w *worldDisplay) captureCrash(c *FrontEnd) bool {
	if w.viewer != nil || c.Screen != ScreenScene || w.point != nil {
		return false
	}
	t := c.Rendering.Flight.TerminalPresentation
	i := int(t.Frames) - 1
	return !t.Completed && i >= 0 && i < len(c.crash.frames) && c.crash.frames[i] == nil
}

func applyPattern(a *gl.Batch, c *FrontEnd, variant int, phase uint64) {
	speed, heading := publishedWind(c)
	a.Wind(variant, phase, speed, heading)
}
func publishedWind(c *FrontEnd) (int, uint16) {
	if c.Mission != nil && c.Mission.Data != nil {
		m := c.Mission.Data.Conditions
		return m.WindSpeed, m.WindDirection
	}
	if p := c.Rendering; p != nil && p.Flight != nil {
		return int(p.Flight.WindStrength) * 2, p.Flight.WindHeading
	}
	return 0, 0
}
