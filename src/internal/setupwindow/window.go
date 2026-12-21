package setupwindow

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/game/sdlraw"
	"gunship2000-assets/internal/branding"
	"gunship2000-assets/internal/sdlruntime"
	"gunship2000-assets/internal/setupfont"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type host struct {
	title                                               string
	scaleOptions                                        ScaleOptions
	preferredScale, scaleLimit                          atomic.Int32
	scale                                               int
	textStroke                                          tcell.Key
	api                                                 api
	screen                                              *screen
	window, renderer, texture                           uintptr
	width, height, cols, rows, texCols, texRows, mx, my int
	buttons                                             tcell.ButtonMask
	keyboardModifiers                                   uint8
	verticalHeld                                        uint8
	navigation                                          NavigationInput
	keyMods                                             tcell.ModMask
	focus, exposed, sampleAgain                         bool
	pixels                                              []byte
	font                                                setupfont.Font
	last                                                *frame
	actions                                             sync.Map
	blur, closeRequest, mouseActivity                   func()
}

// Post host work through the same FIFO as keyboard and mouse events. The
// tview owner alone applies controller samples and changes widgets. Posting
// applies backpressure and is released by screen.Fini on shutdown.
func (h *host) action(f func()) {
	ev := tcell.NewEventKey(tcell.Key(-4096), 0, 0)
	h.actions.Store(ev, f)
	h.screen.PostEventWait(ev)
}
func (h *host) resize() {
	var w, y int32
	h.api.size(h.window, &w, &y)
	h.width, h.height = max(1, int(w)), max(1, int(y))
	limit := largestScale(h.width, h.height)
	h.scaleLimit.Store(int32(limit))
	scale := min(int(h.preferredScale.Load()), limit)
	if h.scale != scale {
		h.scale = scale
		title := h.title
		if scale != unitScale {
			title = fmt.Sprintf("%s · UI %.2fx", title, float64(scale)/unitScale)
		}
		h.api.setTitle(h.window, title)
	}
	c, r := gridSize(h.width, h.height, scale)
	if c != h.cols || r != h.rows {
		h.cols, h.rows = c, r
		h.screen.resize(c, r)
		h.screen.PostEventWait(tcell.NewEventResize(c, r))
	}
	h.exposed = true
}

func (h *host) draw() error {
	f := h.screen.front()
	if f == nil || f.cols != h.cols || f.rows != h.rows || f == h.last && !h.exposed {
		return nil
	}
	if f != h.last {
		w, y := int32(f.cols*setupfont.Width), int32(f.rows*setupfont.Height)
		if f.cols != h.texCols || f.rows != h.texRows {
			if h.texture != 0 {
				h.api.destroyTexture(h.texture)
			}
			h.texture = h.api.createTexture(h.renderer, rgba32, 1, w, y)
			if h.texture == 0 {
				return fmt.Errorf("SETUP cell texture: %s", h.api.lastError())
			}
			h.texCols, h.texRows = f.cols, f.rows
			h.pixels = make([]byte, int(w)*int(y)*4)
		}
		paint(f, h.font, h.pixels)
		if h.api.updateTexture(h.texture, 0, &h.pixels[0], w*4) != 0 {
			return fmt.Errorf("SETUP texture update: %s", h.api.lastError())
		}
		h.last = f
	}
	if h.exposed && h.api.setTextureScaleMode != nil {
		mode := int32(0) // SDL_ScaleModeNearest
		if h.scale < unitScale {
			// A nearest-neighbour reduction can drop a thin glyph stroke
			// entirely. Sample adjacent bitmap pixels for the smaller UI.
			mode = 1 // SDL_ScaleModeLinear
		}
		h.api.setTextureScaleMode(h.texture, mode)
	}
	// Present once at the effective scale, mapping window units to drawable
	// pixels on HiDPI. The grid already fits the current window.
	var dw, dh int32
	if h.api.outputSize(h.renderer, &dw, &dh) != 0 {
		return fmt.Errorf("SETUP drawable size: %s", h.api.lastError())
	}
	cw, ch := gridExtent(h.width, h.height, f.cols, f.rows, h.scale)
	dst := [4]int32{0, 0, int32((int(dw)*cw + h.width/2) / h.width), int32((int(dh)*ch + h.height/2) / h.height)}
	if h.api.clear(h.renderer) != 0 || h.api.copyTexture(h.renderer, h.texture, 0, &dst) != 0 {
		return fmt.Errorf("SETUP display: %s", h.api.lastError())
	}
	h.api.present(h.renderer)
	h.exposed = false
	return nil
}

func Run(title string, app *tview.Application, run func() error, open func() (controllers.Backend, error), input NavigationInput, blur, closeRequest func(), scale ScaleOptions) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := &host{screen: &screen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}, blur: blur, title: title, scaleOptions: scale}
	h.mouseActivity = func() { h.action(input.PhysicalActivity) }
	preferred := scale.Preferred
	if preferred < minScale || preferred > maxScale {
		preferred = unitScale
	}
	h.preferredScale.Store(int32(preferred))
	lib, err := sdlruntime.Open()
	if err != nil {
		return err
	}
	defer sdlruntime.Close(lib)
	if err = h.api.bind(lib); err != nil {
		return err
	}
	a := &h.api
	h.navigation = input
	a.hint("SDL_VIDEO_X11_WMCLASS", "org.goship2000.Setup")
	if a.init(0x20) != 0 {
		return fmt.Errorf("initialize SDL video: %s", a.lastError())
	}
	defer a.quit(0x20)
	const centered = 0x2fff0000
	h.window = a.createWindow(title, centered, centered, 960, 600, 0x20|0x2000) // resizable, high DPI
	if h.window == 0 {
		return fmt.Errorf("open SETUP window: %s", a.lastError())
	}
	defer a.destroyWindow(h.window)
	a.minSize(h.window, 640, 400)
	a.setIcon(h.window, branding.SetupIconPNG)
	a.hint("SDL_RENDER_SCALE_QUALITY", "0")        // Nearest-neighbour for the existing cell texture.
	h.renderer = a.createRenderer(h.window, -1, 1) // software; SETUP requires no GPU or prepared assets
	if h.renderer == 0 {
		return fmt.Errorf("create SETUP software renderer: %s", a.lastError())
	}
	defer a.destroyRenderer(h.renderer)
	defer func() {
		if h.texture != 0 {
			a.destroyTexture(h.texture)
		}
	}()
	h.font, err = setupfont.Load()
	if err != nil {
		return err
	}
	if open == nil {
		open = func() (controllers.Backend, error) { return sdlraw.Open() }
	}
	b, inputErr := open()
	if b != nil {
		defer b.Close()
	}
	pads := openPads(lib, a)
	defer pads.shutdown(a)
	h.focus = a.flags(h.window)&0x200 != 0
	a.startText()
	defer a.stopText()
	prior := app.GetInputCapture()
	app.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		if f, ok := h.actions.LoadAndDelete(e); ok {
			f.(func())()
			return nil
		}
		if e.Key() == repeatBackspace {
			if _, editing := app.GetFocus().(*tview.InputField); !editing {
				return nil
			}
			e = tcell.NewEventKey(tcell.KeyBackspace2, 0, e.Modifiers())
		}
		if e.Key() == UIRefreshKey {
			return prior(e)
		}
		input.PhysicalActivity()
		if e.Key() == scalePress || e.Key() == scaleRepeat {
			if h.scaleOptions.Allow != nil && h.scaleOptions.Allow() {
				if e.Key() == scalePress {
					delta := 1
					if e.Rune() == '-' {
						delta = -1
					}
					h.adjustScale(delta)
				}
				return nil
			}
			e = tcell.NewEventKey(tcell.KeyRune, e.Rune(), e.Modifiers())
		}
		if prior != nil {
			return prior(e)
		}
		return e
	})
	app.SetScreen(h.screen).EnablePaste(true)
	h.closeRequest = func() { h.action(closeRequest) }
	h.resize()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if v := recover(); v != nil {
				done <- fmt.Errorf("SETUP UI: %v", v)
			}
		}()
		done <- run()
	}()
	if inputErr != nil {
		h.action(func() {
			input.Sample(controllers.Snapshot{Error: inputErr.Error()}, true, nil, time.Now(), h.adjustScale)
		})
	}

	var next, tick, arrowsAt time.Time
	var oldPads []Gamepad
	var previous controllers.Snapshot
	var displayErr error
	for {
		select {
		case err := <-done:
			if displayErr != nil {
				return displayErr
			}
			return err
		default:
		}
		if h.scale != min(int(h.preferredScale.Load()), int(h.scaleLimit.Load())) {
			h.resize()
		}
		if displayErr == nil {
			if displayErr = h.draw(); displayErr != nil {
				h.screen.PostEventWait(tcell.NewEventError(displayErr))
			}
		}
		var ev event
		if a.wait(&ev, 16) != 0 {
			h.dispatch(&ev)
			for i := 0; i < 128 && a.poll(&ev) != 0; i++ {
				h.dispatch(&ev)
			}
		}
		now := time.Now()
		if h.focus && h.verticalHeld != 0 && !now.Before(arrowsAt) {
			arrowsAt = now.Add(12 * time.Millisecond)
			h.action(func() { input.TickVerticalKey(time.Now()) })
		}
		if b != nil && h.focus && !now.Before(next) {
			next = now.Add(40 * time.Millisecond)
			s, e := b.Poll()
			if e != nil {
				s.Error = e.Error()
			}
			for id, state := range s.States {
				state.KeyboardModifiers = h.keyboardModifiers
				s.States[id] = state
			}
			now := time.Now()
			g := pads.poll()
			changed := h.sampleAgain || !reflect.DeepEqual(s, previous)
			direction := false
			for _, p := range g {
				direction = direction || p.Buttons&(15<<11) != 0 || p.X < -13000 || p.X > 13000 || p.Y < -13000 || p.Y > 13000
			}
			for _, p := range g {
				if p.Buttons&(3<<11) != 0 || p.Y < -13000 || p.Y > 13000 {
					next = now.Add(12 * time.Millisecond)
					break
				}
			}
			if changed || direction || !reflect.DeepEqual(g, oldPads) || input.CaptureArmed() && now.After(tick) {
				h.sampleAgain = false
				previous, oldPads = s, g
				tick = now.Add(250 * time.Millisecond)
				h.action(func() { input.Sample(s, changed, g, now, h.adjustScale) })
			}
		}
	}
}
