//go:build !headless

package menus

import (
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/internal/presentationstats"
	"runtime"
	"slices"
	"time"
)

// The desktop owns the modal. No flight pause, replay operation or input command
// is submitted. The opening pause state and interpolation snapshots stay intact.
type graphicsWindow struct {
	surfacePreview
	accepted *pendingGraphics
	safe     bool

	confirmAfterUpload bool
	menuHeld           map[string]bool
	menu               *graphicsOptions
	consumed           map[int32]bool
	windowed           displayWindow
	mode               configuration.WindowMode
	placement          *windowPlacement
	pending            *displayWindow
	deadline           time.Time
	handoff            *displayWindow
	nativeWayland      bool
	desktop            *desktopFullscreen
	handoffDeadline    time.Time
}

// Quarantine only the menu buttons that remain physically held on exit.
// Unrelated flight inputs can be sampled on the first live frame.
func (s *graphicsWindow) consumeHeldMenuKeys() {
	for _, key := range [...]int32{rl.KeyEnter, rl.KeyKpEnter, rl.KeyEscape, rl.KeyLeft, rl.KeyRight, rl.KeyDown, rl.KeyUp, rl.KeyO, rl.KeyL} {
		if rl.IsKeyDown(key) {
			if s.consumed == nil {
				s.consumed = make(map[int32]bool)
			}
			s.consumed[key] = true
		}
	}
}

// A mission point owns input through confirmation, reconstruction and the
// fade. Held keyboard controls must make a fresh press after that transition.
func (s *graphicsWindow) consumeHeldPointKeys() {
	for key := int32(rl.KeySpace); key <= rl.KeyRightSuper; key++ {
		if rl.IsKeyDown(key) {
			if s.consumed == nil {
				s.consumed = make(map[int32]bool)
			}
			s.consumed[key] = true
		}
	}
}

func (s *graphicsWindow) keyDown(key int32) bool {
	return !s.consumed[key] && rl.IsKeyDown(key)
}

func (s *graphicsWindow) keyPressed(key int32) bool { return !s.consumed[key] && rl.IsKeyPressed(key) }

// Fullscreen dimensions describe the monitor. Keep the client's last windowed
// rectangle separately so a temporary shortcut or cancelled preview can restore it.
func (s *graphicsWindow) currentWindow() displayWindow {
	if s.handoff != nil {
		return *s.handoff
	}
	if s.mode == configuration.Windowed && s.placement == nil {
		s.windowed = s.observedClient()
	}
	w := s.windowed
	w.mode = s.mode
	return w
}
func (s *graphicsWindow) setDisplayWindow(w displayWindow) {
	current := s.currentWindow()
	if s.mode == configuration.Windowed && s.placement == nil {
		s.desktop.rememberFrame()
	}
	s.placement = nil
	if current == w && s.handoff == nil && (w.mode != configuration.Windowed || s.observedClient() == w) {
		return
	}
	// Leave the old style before setting the return rectangle for the next.
	if s.handoff != nil {
		s.handoff = &w
		return
	}
	// Native Wayland exposes one compositor fullscreen state. Changing
	// styles there needs no detach/reattach, which would also discard
	// libdecor's windowed size during the asynchronous configure.
	if s.nativeWayland && s.mode != configuration.Windowed && w.mode != configuration.Windowed {
		s.mode = w.mode
		return
	}
	wasManaged, managed := s.desktop.manages(s.mode), s.desktop.manages(w.mode)
	if wasManaged {
		if managed && w.monitor == current.monitor {
			s.mode, s.windowed = w.mode, w
			return
		}
		s.desktop.request(false)
		s.handoff = &w
		s.handoffDeadline = time.Now().Add(time.Second)
		return
	}
	switch s.mode {
	case configuration.FullScreen:
		if rl.IsWindowFullscreen() {
			rl.ToggleFullscreen()
		}
	case configuration.Borderless:
		if s.nativeWayland {
			rl.ToggleFullscreen()
		} else if runtime.GOOS == "linux" {
			rl.ToggleBorderlessWindowed()
			// GLFW ignores decoration changes while attached to a monitor.
			// Raylib attempted to decorate before detaching. Reapply after.
			rl.SetWindowState(rl.FlagWindowUndecorated)
			rl.ClearWindowState(rl.FlagWindowUndecorated)
		} else {
			rl.ClearWindowState(rl.FlagWindowUndecorated | rl.FlagWindowTopmost)
		}
	}
	s.enterWindow(w)
}
func (s *graphicsWindow) enterWindow(w displayWindow) {
	if w.mode == configuration.Windowed || w.monitor != rl.GetCurrentMonitor() {
		rl.SetWindowSize(w.width, w.height)
		if !s.nativeWayland {
			rl.SetWindowPosition(w.x, w.y)
		}
	}
	s.mode = w.mode
	if w.mode == configuration.Windowed {
		s.placement = &windowPlacement{target: w, started: time.Now()}
	} else {
		s.windowed = w
	}
	if s.desktop.manages(w.mode) {
		s.desktop.request(true)
		return
	}
	switch w.mode {
	case configuration.FullScreen:
		rl.ToggleFullscreen()
	case configuration.Borderless:
		if s.nativeWayland {
			rl.ToggleFullscreen()
		} else if runtime.GOOS == "linux" {
			// Ask the compositor for fullscreen at the current desktop mode.
			// GLFW compares that mode before issuing any XRandR mode change.
			rl.ToggleBorderlessWindowed()
		} else {
			monitor := w.monitor
			if monitor < 0 || monitor >= rl.GetMonitorCount() {
				monitor = rl.GetCurrentMonitor()
			}
			pos := rl.GetMonitorPosition(monitor)
			rl.SetWindowState(rl.FlagWindowUndecorated | rl.FlagWindowTopmost)
			rl.SetWindowPosition(int(pos.X), int(pos.Y))
			rl.SetWindowSize(rl.GetMonitorWidth(monitor), rl.GetMonitorHeight(monitor))
		}
	}
}

func (s *graphicsWindow) matches(w displayWindow) bool {
	if s.handoff != nil || s.mode != w.mode {
		return false
	}
	actual := s.observedClient()
	if w.mode == configuration.Windowed {
		return !rl.IsWindowFullscreen() && actual.width == w.width && actual.height == w.height
	}
	if s.desktop.manages(w.mode) {
		if !s.desktop.fullscreen() {
			return false
		}
	} else if w.mode == configuration.FullScreen && !rl.IsWindowFullscreen() {
		return false
	}
	m := w.monitor
	if m < 0 || m >= rl.GetMonitorCount() {
		return false
	}
	pos := rl.GetMonitorPosition(m)
	return actual.width == rl.GetMonitorWidth(m) && actual.height == rl.GetMonitorHeight(m) && (s.nativeWayland || actual.x == int(pos.X) && actual.y == int(pos.Y))
}

func (s *graphicsWindow) input(o *WindowOptions, keys []int32, alt, controllerRequest, closing bool, meter **presentationstats.Meter) (blocked bool, notice string) {
	if w := s.handoff; w != nil {
		if !s.desktop.fullscreen() {
			s.handoff = nil
			s.enterWindow(*w)
		} else if time.Now().After(s.handoffDeadline) {
			s.handoff, s.pending = nil, nil
			if s.menu != nil {
				s.menu.draft.window = s.currentWindow()
				s.menu.dirty = true
			}
			notice = "The desktop declined the window change."
		}
	}
	if s.placement != nil {
		if !s.settlePlacement() {
			notice = "The desktop could not restore the requested window placement."
		}
	}
	if runtime.GOOS != "linux" && s.mode == configuration.Borderless {
		// Cover the taskbar while playing; let other applications come forward on Alt+Tab.
		if focused, above := rl.IsWindowFocused(), rl.IsWindowState(rl.FlagWindowTopmost); focused != above {
			if focused {
				rl.SetWindowState(rl.FlagWindowTopmost)
			} else {
				rl.ClearWindowState(rl.FlagWindowTopmost)
			}
		}
	}
	if s.menu == nil {
		control := s.keyDown(rl.KeyLeftControl) || s.keyDown(rl.KeyRightControl) || slices.Contains(keys, int32(rl.KeyLeftControl)) || slices.Contains(keys, int32(rl.KeyRightControl))
		shift := s.keyDown(rl.KeyLeftShift) || s.keyDown(rl.KeyRightShift) || slices.Contains(keys, int32(rl.KeyLeftShift)) || slices.Contains(keys, int32(rl.KeyRightShift))
		page := graphicsChord(alt, control, shift)
		// Right Alt may synthesize Ctrl+Alt (AltGr). Only accept physical left Alt.
		if alt && control && !shift && (s.keyDown(rl.KeyLeftAlt) || slices.Contains(keys, int32(rl.KeyLeftAlt))) && !s.keyDown(rl.KeyRightAlt) && !slices.Contains(keys, int32(rl.KeyRightAlt)) {
			page = debugRoot
		}
		if s.keyDown(rl.KeyLeftSuper) || s.keyDown(rl.KeyRightSuper) || slices.Contains(keys, int32(rl.KeyLeftSuper)) || slices.Contains(keys, int32(rl.KeyRightSuper)) {
			page = -1
		}
		if !(controllerRequest || page >= 0 && slices.Contains(keys, int32(rl.KeyO))) || !rl.IsWindowFocused() || closing {
			return false, notice
		}
		if _, p := graphicsScene(o.FrontEnd); p == nil {
			return false, notice
		}
		prefs := displayPreferences{o.Runtime, s.currentWindow(), o.DrawFPSCPU}
		s.menuHeld = nil
		s.menu = &graphicsOptions{gpu: o.GPU, draft: prefs, original: prefs, dirty: true}
		if control && !controllerRequest {
			s.menu.openDebug(o.FrontEnd)
			s.menu.surfacePreview = s.surfacePreview
			s.menu.beginPort(o)
			s.menu.page = page
		}
		return true, ""
	}
	g := s.menu
	if s.pending != nil && s.placement == nil {
		if s.matches(*s.pending) {
			if s.mode == configuration.Windowed {
				g.draft.window = s.currentWindow()
			}
			s.pending = nil
		} else if s.handoff == nil && time.Now().After(s.deadline) {
			if s.mode == configuration.Windowed && s.pending.mode == configuration.Windowed {
				g.draft.window = s.currentWindow()
				g.dirty = true
				s.pending = nil
				notice = "Window size limited by the desktop."
			} else {
				s.setDisplayWindow(g.original.window)
				g.draft.window = g.original.window
				g.windowChosen = false
				s.pending = nil
				g.dirty = true
				notice = "Window change unavailable. Restoring the opening window."
			}
		}
	}
	keys = g.barKeys(keys, time.Now(), rl.IsWindowFocused() && !closing, rl.IsKeyDown(rl.KeyLeft), rl.IsKeyDown(rl.KeyRight))
	// A fresh press takes precedence over a repeat from the opposite key.
	if g.page == 0 && g.row == 3 && rl.IsWindowFocused() && !slices.Contains(keys, rl.KeyLeft) && !slices.Contains(keys, rl.KeyRight) && rl.IsKeyDown(rl.KeyLeft) != rl.IsKeyDown(rl.KeyRight) {
		for _, key := range [...]int32{rl.KeyLeft, rl.KeyRight} {
			if rl.IsKeyDown(key) && rl.IsKeyPressedRepeat(key) {
				keys = append(keys, key)
			}
		}
	}
	// Several key makes may arrive in one poll. Advance the list for each
	// one, but only send the final preview in that frame to the desktop.
	sizeBeforePoll := g.draft.runtime.SimulationResolution
	windowChanged := false
	previewWindow := func() {
		if !windowChanged {
			return
		}
		w := g.draft.window
		if w.mode != configuration.Windowed {
			// A burst of arrows may have crossed a numerical row that was
			// never presented. Only a genuine client rectangle is a return point.
			returnTo := s.currentWindow()
			returnTo.mode = w.mode
			w, g.draft.window = returnTo, returnTo
		} else {
			current := s.currentWindow()
			w.x, w.y, w.monitor = current.x, current.y, rl.GetCurrentMonitor()
			if g.gpu.OpenGL {
				w = fitExtendedWindow(w)
			}
		}
		s.setDisplayWindow(w)
		if w.mode == configuration.Windowed && s.handoff == nil && s.placement == nil {
			s.placement = &windowPlacement{target: w, started: time.Now()}
		}
		s.pending = &w
		s.deadline = time.Now().Add(550 * time.Millisecond)
		windowChanged = false
	}
	for _, key := range keys {
		if closing {
			break
		}
		switch key {
		case rl.KeyUp:
			g.move(-1)
		case rl.KeyDown:
			g.move(1)
		case rl.KeyRight, rl.KeyLeft:
			before := g.draft
			d := 1
			if key == rl.KeyLeft {
				d = -1
			}
			g.cycle(d)
			if g.page != 0 {
				g.previewAir(o.FrontEnd, g.air)
			}
			if before.runtime != g.draft.runtime {
				applyDisplay(o.FrontEnd, g.draft.runtime)
				if before.runtime.PresentationFPS != g.draft.runtime.PresentationFPS {
					rl.SetTargetFPS(int32(g.draft.runtime.PresentationFPS))
				}
			}
			if g.page == 0 && g.row == 3 {
				windowChanged = true
			}
			if before.meter != g.draft.meter {
				*meter = presentationstats.Start(g.draft.meter)
			}
		case rl.KeyEnter, rl.KeyKpEnter:
			if alt {
				continue
			}
			if g.page != 0 && g.debugAction() {
				g.previewAir(o.FrontEnd, g.air)
				continue
			}
			previewWindow()
			if s.pending != nil && (s.placement != nil || !s.matches(*s.pending)) {
				return true, "Waiting for the window change."
			}
			if s.pending != nil && s.mode == configuration.Windowed {
				g.draft.window = s.currentWindow()
			}
			// A second key in this poll can confirm a size we haven't uploaded yet.
			if g.draft.runtime.SimulationResolution != sizeBeforePoll || g.gpu != o.GPU || g.choseRenderer || g.gpu.OpenGL {
				s.confirmAfterUpload = true
				return true, ""
			}
			return true, s.confirm(o)
		case rl.KeyEscape:
			closing = true
		default:
			continue
		}
		g.dirty = true
	}
	if !closing {
		previewWindow()
	}
	if closing {
		s.restoreRuntime(o, rl.SetTargetFPS)
		if s.currentWindow() != g.original.window || s.pending != nil {
			s.setDisplayWindow(g.original.window)
		}
		if g.original.meter != g.draft.meter {
			*meter = presentationstats.Start(g.original.meter)
		}
		s.menu = nil
		s.consumeHeldMenuKeys()
		s.pending = nil
	}
	return true, notice
}

func (s *graphicsWindow) confirm(o *WindowOptions) string {
	s.confirmAfterUpload = false
	g := s.menu
	if g.shortcut {
		o.transientRenderer = true
	} else {
		if s.accepted == nil {
			s.accepted = &pendingGraphics{}
		}
		if !s.accepted.accept(g, o.GPU) {
			s.accepted = nil
		}
		s.safe = false
	}
	s.pending = nil
	if g.active {
		o.Port = g.edit
		o.FrontEnd.Runtime.GPSOverviewKeyboardDivisor = g.edit.Runtime.GPSOverviewKeyboardDivisor
		o.FrontEnd.CareerEndPresentation = g.edit.CareerEndPresentation
	}
	o.Runtime = g.draft.runtime
	o.DrawFPSCPU = g.draft.meter
	if g.choseRenderer && !g.shortcut {
		o.transientRenderer = false
	}
	if g.surfacePage() || g.preset {
		s.surfacePreview = g.surfacePreview
		if g.surfacePage() {
			if g.page == debugGround {
				o.Port.GroundDetail = g.ground
			} else {
				o.Port.WaterDetail = g.water
			}
		}
	}
	o.GPU = g.gpu
	s.menu = nil
	s.consumeHeldMenuKeys()
	return ""
}

func (s *graphicsWindow) restoreRuntime(o *WindowOptions, setFPS func(int32)) bool {
	s.confirmAfterUpload = false
	g := s.menu
	if g != nil && g.page != 0 {
		g.edit = g.start
		g.dirty = true
		g.preset = false
		g.chosePattern = false
		g.air = g.opening
		g.previewAir(o.FrontEnd, g.opening)
	}
	if g == nil || (g.original.runtime == g.draft.runtime && g.gpu == o.GPU) {
		return false
	}
	if g.original.runtime.PresentationFPS != g.draft.runtime.PresentationFPS {
		setFPS(int32(g.original.runtime.PresentationFPS))
	}
	g.gpu = o.GPU
	g.choseRenderer = false
	g.draft.runtime = g.original.runtime
	applyDisplay(o.FrontEnd, g.original.runtime)
	g.dirty = true
	return true
}

// The modal has its own binding epoch so an opening chord cannot confirm
// a choice or double as a flight command. Follow the point-dialog selectors.
func (s *graphicsWindow) controllerKeys(g *gameController, keys []int32, focused bool) []int32 {
	if g == nil || g.live == nil {
		return keys
	}
	actions := [...]struct {
		id  string
		key int32
	}{
		{"menu.cancel", rl.KeyEscape}, {"menu.selector2", rl.KeyEscape},
		{"menu.confirm", rl.KeyEnter}, {"menu.selector1", rl.KeyEnter},
		{"menu.up", rl.KeyUp}, {"menu.down", rl.KeyDown}, {"menu.left", rl.KeyLeft}, {"menu.right", rl.KeyRight},
	}
	sample := g.live.PollBindings("graphics-dialog", focused, false, controllers.GPSNone, func(id string) bool {
		for _, a := range actions {
			if a.id == id {
				return true
			}
		}
		return false
	})
	for _, a := range actions {
		if sample.Down[a.id] && !s.menuHeld[a.id] {
			keys = append(keys, a.key)
			break
		}
	}
	s.menuHeld = sample.Down
	return keys
}

// F10 counts only once the GPS interface actually owns the flight.
// Retry failed saves on the next safe transition, never on a frame timer.
func (s *graphicsWindow) flush(o WindowOptions, exit bool) error {
	if s.accepted == nil {
		return nil
	}
	_, flight := graphicsScene(o.FrontEnd)
	was := s.safe
	s.safe = flight == nil
	if !exit && (!s.safe || was) {
		return nil
	}
	if err := s.accepted.save(o); err != nil {
		return fmt.Errorf("graphics preferences pending: %w", err)
	}
	s.accepted = nil
	return nil
}

func (g *graphicsOptions) barKeys(keys []int32, now time.Time, active, left, right bool) []int32 {
	slider := g.surfacePage() && g.row >= 1 && g.row <= 3 || g.page == portPage && g.row == 2 || g.page == 0 && g.row >= 5 && g.row <= 6 || g.page == debugAir && g.airIndex() >= 0 && g.row >= 1 && g.row <= 3 || g.page == debugWeather && g.row >= 2 && g.row <= 6
	return g.hold.poll(keys, now, active && slider, left, right, rl.KeyLeft, rl.KeyRight)
}

func fitExtendedWindow(w displayWindow) displayWindow {
	if !configuration.ExtendedSize(w.String()) {
		return w
	}
	mw, mh := rl.GetMonitorWidth(w.monitor), rl.GetMonitorHeight(w.monitor)
	if mw > 0 && mh > 0 && (w.width > mw || w.height > mh) {
		unit := max(80, min((mw-32)/4, (mh-80)/3))
		w.width, w.height = unit*4, unit*3
		pos := rl.GetMonitorPosition(w.monitor)
		w.x, w.y = int(pos.X)+(mw-w.width)/2, int(pos.Y)+(mh-w.height)/2
	}
	return w
}
