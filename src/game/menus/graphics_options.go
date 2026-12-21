package menus

import (
	"fmt"
	"gunship2000-assets/internal/distance"
	"image"

	"slices"

	"gunship2000-assets/game/configuration"
)

type displayWindow struct {
	width, height int
	x, y          int
	monitor       int
	mode          configuration.WindowMode
}

func (w displayWindow) String() string { return w.mode.Label(w.width, w.height) }

type displayPreferences struct {
	runtime configuration.RuntimeOptions
	window  displayWindow
	meter   bool
}
type graphicsOptions struct {
	portDraft
	hold sliderRepeat
	debugOptions
	choseRenderer, chosePattern, shortcut bool
	gpu                                   configuration.GraphicsDevice
	original, draft                       displayPreferences
	row                                   int
	windowChosen, dirty                   bool
	windowCursor                          string // Last requested list entry, even if the desktop refused its dimensions.
	image                                 *image.RGBA
}

func graphicsScene(c *FrontEnd) (*FrontEnd, *RenderingPreview) {
	if c == nil {
		return nil, nil
	}
	switch c.Screen {
	case ScreenScene:
	case ScreenReplay:
		if c.Viewer == nil || !c.Viewer.Practice || c.Viewer.Playback == nil {
			return nil, nil
		}
		c = c.Viewer.Playback.Engine
		if c == nil || c.Screen != ScreenScene {
			return nil, nil
		}
	default:
		return nil, nil
	}
	p := c.Rendering
	if p == nil || p.GPS != nil {
		return nil, nil
	}
	return c, p
}

// Nominal NAV km along one axis from the centre cell to the outer ring.
// One ring is 8192 / 8000 km. Object grids are one ring smaller.
func flightRange(level int, objects bool) string {
	if level <= 0 {
		return "Original"
	}
	if level > distance.Extreme {
		return "Entire Map"
	}
	ring := level + 2
	if objects {
		ring--
	}
	return [...]string{"", "1.0 km", "2.0 km", "3.1 km", "4.1 km", "5.1 km", "6.1 km", "7.2 km", "8.2 km", "9.2 km", "10.2 km"}[ring]
}

func (g *graphicsOptions) values() []string {
	r := g.draft.runtime
	res := r.SimulationResolution
	if res == "" {
		if r.SimulationRenderScale == 2 {
			res = "640x480"
		} else {
			res = "320x200"
		}
	}
	backend, rate := g.gpu.Renderer(r), "10fps (Legacy)"

	if r.PresentationMode == "smooth" {
		rate = "60fps"
		if g.gpu.OpenGL {
			rate = fmt.Sprintf("%dfps", r.PresentationFPS)
		}
	}
	fps := "False"
	if g.draft.meter {
		fps = "True"
	}
	d := g.gpu.DisplayDistance(r)
	v := []string{res, configuration.RendererLabel(backend), rate, g.draft.window.String(), fps, flightRange(d.Terrain, false), flightRange(d.Objects, true)}
	if g.gpu.OpenGL {
		sync := "Off"
		if g.gpu.VSync {
			sync = "On"
		}
		v = append(v, sync)
	}
	return v
}
func (g *graphicsOptions) cycle(delta int) {
	d := &g.draft
	var choices []string
	if g.page != 0 {
		g.debugAdjust(delta)
		return
	}
	switch g.row {
	case 0:
		choices = g.gpu.Sizes(configuration.DisplayResolutions())
	case 1:
		g.gpu.Cycle(&d.runtime, delta)
		g.choseRenderer = true
		return
	case 2:
		_ = g.gpu.SetRate(&d.runtime, cycleText(g.gpu.Rates(), g.gpu.Rate(d.runtime), delta))
		return
	case 7:
		if g.gpu.OpenGL {
			g.gpu.VSync = !g.gpu.VSync
		}
		return
	case 3:
		choices = g.gpu.Windows()
	case 5, 6:
		if g.gpu.Renderer(d.runtime) == configuration.Integer {
			return
		}
		g.gpu.Adjust(&d.runtime.Distance, g.row == 6, delta)
		return
	case 4:
		d.meter = !d.meter
		return
	}
	selected := g.values()[g.row]
	if g.row == 3 && g.windowCursor != "" {
		selected = g.windowCursor
	}
	i := slices.Index(choices, selected)
	if i < 0 && delta < 0 {
		i = 0
	}
	choice := choices[(i+delta+len(choices))%len(choices)]
	if g.row == 0 {
		_ = d.runtime.SetResolution(choice)
		return
	}
	g.windowCursor = choice
	switch choice {
	case configuration.BorderlessLabel:
		d.window.mode = configuration.Borderless
	case configuration.FullScreenLabel:
		d.window.mode = configuration.FullScreen
	default:
		d.window.mode = configuration.Windowed
		fmt.Sscanf(choice, "%dx%d", &d.window.width, &d.window.height)
	}
	g.windowChosen = true
}
func applyDisplay(c *FrontEnd, r configuration.RuntimeOptions) {
	engine, p := graphicsScene(c)
	if p == nil {
		return
	}
	referenceChanged := p.Scene.RenderScale != r.SimulationRenderScale || p.Scene.Resolution != r.SimulationResolution || p.Scene.FloatingGeometry != r.FloatingGeometry || p.presentation.mode != r.PresentationMode
	for _, e := range []*FrontEnd{c, engine} {
		e.Runtime.SimulationResolution = r.SimulationResolution
		e.Runtime.SimulationRenderScale = r.SimulationRenderScale
		e.Runtime.Distance = r.Distance.Normalized()
		e.Runtime.FloatingGeometry = r.FloatingGeometry
		e.Runtime.PresentationMode = r.PresentationMode
		e.Runtime.PresentationFPS = r.PresentationFPS
	}
	p.Scene.RenderScale, p.Scene.Resolution, p.Scene.FloatingGeometry = r.SimulationRenderScale, r.SimulationResolution, r.FloatingGeometry
	p.distance = r.Distance.Normalized()
	p.presentation.mode = r.PresentationMode
	if n := p.Scene.TargetPixels(); n != len(p.Frame) {
		p.Frame = make([]byte, n)
		p.worldFrame = make([]byte, n)
	}
	if referenceChanged {
		p.presentation.referenceDirty = true
	}
	p.Dirty = true
}

func (g *graphicsOptions) move(delta int) {
	if g.page != 0 {
		rows, _, _ := g.debugRows()
		g.row = (g.row + delta + len(rows)) % len(rows)
		return
	}
	n := 7
	if g.gpu.OpenGL {
		n++
	}
	g.row = (g.row + delta + n) % n
}
func (g *graphicsOptions) drawPanel(c *FrontEnd, indexed []byte, scale int) error {
	if g.page != 0 {
		labels, values, sliders := g.debugRows()
		title := [...]string{"", "GRAPHICS DEBUG", "ATMOSPHERIC VISIBILITY", "WEATHER EFFECTS", "PORT SETTINGS  * NEXT START", "GROUND DETAIL", "WATER DETAIL"}[g.page]
		return c.Office.Assets.Cockpit.DrawGraphicsDebug(indexed, title, labels, values, sliders, g.row, scale)
	}
	v := g.values()
	labels := []string{"RESOLUTION", "RENDERING", "FRAMERATE", "WINDOW", "SHOW FPS", "TERRAIN DISTANCE", "OBJECT DISTANCE"}
	if g.gpu.OpenGL {
		labels = append(labels, "VERTICAL SYNC")
	}
	return c.Office.Assets.Cockpit.DrawGraphicsMenu(indexed, labels, v, g.row, scale, g.gpu.DisplayDistance(g.draft.runtime), g.gpu.Limit())
}

func (g *graphicsOptions) compose(c *FrontEnd) (*image.RGBA, error) {
	if !g.dirty && g.image != nil {
		return g.image, nil
	}
	_, p := graphicsScene(c)
	indexed := slices.Clone(c.Frame(false))
	if p.Error != nil {
		return nil, p.Error
	}
	img, e := indexedFrameRGBAInto(indexed, c.CurrentPalette(), g.image)
	if e != nil {
		return nil, e
	}
	c.applySkyPresentation(img, indexed)
	pal := c.CurrentPalette()
	if e = g.drawPanel(c, indexed, p.Scene.Scale()); e != nil {
		return nil, e
	}
	l := p.Scene.Layout()
	for y := l.Y[40]; y < l.Y[157]; y++ {
		for x := l.X[23]; x < l.X[297]; x++ {
			img.Set(x, y, pal[indexed[y*l.Width+x]])
		}
	}
	g.image, g.dirty = img, false
	return img, nil
}
