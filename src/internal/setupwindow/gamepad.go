package setupwindow

import (
	"github.com/ebitengine/purego"
	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/internal/sdlruntime"
	"time"
)

// Gamepad carries SDL's mapped controls. The raw joystick snapshot remains
// the sole input to assignment capture, including on the navigation device.
type Gamepad struct {
	Instance, Player int32
	Buttons          uint32
	X, Y             int16
}

type mappedPads struct {
	count                            func() int32
	instance, recognised, deviceType func(int32) int32
	open                             func(int32) uintptr
	close                            func(uintptr)
	player                           func(uintptr) int32
	button                           func(uintptr, int32) uint8
	axis                             func(uintptr, int32) int16
	handles                          map[int32]uintptr
}

// Mapped navigation is optional. A missing SDL facility leaves raw capture
// and keyboard/mouse SETUP available.
func openPads(lib uintptr, a *api) *mappedPads {
	p := &mappedPads{handles: make(map[int32]uintptr)}
	for _, f := range []struct {
		name string
		dst  any
	}{
		{"NumJoysticks", &p.count}, {"JoystickGetDeviceInstanceID", &p.instance},
		{"IsGameController", &p.recognised}, {"JoystickGetDeviceType", &p.deviceType},
		{"GameControllerOpen", &p.open}, {"GameControllerClose", &p.close},
		{"GameControllerGetButton", &p.button}, {"GameControllerGetAxis", &p.axis},
	} {
		addr, err := sdlruntime.Symbol(lib, "SDL_"+f.name)
		if err != nil {
			return nil
		}
		purego.RegisterFunc(f.dst, addr)
	}
	if addr, err := sdlruntime.Symbol(lib, "SDL_GameControllerGetPlayerIndex"); err == nil {
		purego.RegisterFunc(&p.player, addr)
	}
	if a.init(0x2000) != 0 {
		return nil
	}
	return p
}

func (p *mappedPads) poll() []Gamepad {
	if p == nil {
		return nil
	}
	var pads []Gamepad
	n := min(p.count(), 64)
	for i := int32(0); i < n; i++ {
		if p.recognised(i) == 0 {
			continue
		}
		if kind := p.deviceType(i); kind != 0 && kind != 1 {
			continue
		}
		id := p.instance(i)
		if id < 0 {
			continue
		}
		h := p.handles[id]
		if h == 0 {
			h = p.open(i)
			if h == 0 {
				continue
			}
			p.handles[id] = h
		}
		g := Gamepad{Instance: id, Player: -1, X: p.axis(h, 0), Y: p.axis(h, 1)}
		if p.player != nil {
			g.Player = p.player(h)
		}
		for _, b := range [...]int32{0, 1, 2, 3, 6, 7, 8, 9, 10, 11, 12, 13, 14} {
			if p.button(h, b) != 0 {
				g.Buttons |= 1 << b
			}
		}
		pads = append(pads, g)
	}
	for id, h := range p.handles {
		present := false
		for _, g := range pads {
			if g.Instance == id {
				present = true
				break
			}
		}
		if !present {
			p.close(h)
			delete(p.handles, id)
		}
	}
	return pads
}
func (p *mappedPads) shutdown(a *api) {
	if p != nil {
		for _, h := range p.handles {
			p.close(h)
		}
		a.quit(0x2000)
	}
}

// Sample and PhysicalActivity run on the tview owner. CaptureArmed is a
// thread-safe hint for ticking the inactivity timer while the device is idle.
type NavigationInput struct {
	Sample           func(controllers.Snapshot, bool, []Gamepad, time.Time, func(int))
	PhysicalActivity func()
	CaptureArmed     func() bool
	VerticalKey      func(tcell.Key, bool, bool, time.Time)
	TickVerticalKey  func(time.Time)
}
