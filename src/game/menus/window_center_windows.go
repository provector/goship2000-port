//go:build !headless

package menus

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"golang.org/x/sys/windows"
	"image"
	"unsafe"
)

var windowUser32 = windows.NewLazySystemDLL("user32.dll")
var monitorForRect = windowUser32.NewProc("MonitorFromRect")
var monitorInfo = windowUser32.NewProc("GetMonitorInfoW")
var windowRect = windowUser32.NewProc("GetWindowRect")
var clientRect = windowUser32.NewProc("GetClientRect")
var toScreen = windowUser32.NewProc("ClientToScreen")

func (*desktopFullscreen) workArea(monitor image.Rectangle) (area image.Rectangle, left, top, right, bottom int) {
	area = monitor
	type rect struct{ l, t, r, b int32 }
	r := rect{int32(monitor.Min.X), int32(monitor.Min.Y), int32(monitor.Max.X), int32(monitor.Max.Y)}
	m, _, _ := monitorForRect.Call(uintptr(unsafe.Pointer(&r)), 2)
	var info struct {
		Size         uint32
		Bounds, Work rect
		Flags        uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := monitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); ok != 0 {
		area = image.Rect(int(info.Work.l), int(info.Work.t), int(info.Work.r), int(info.Work.b))
	}
	h := uintptr(rl.GetWindowHandle())
	var outer, client rect
	var origin struct{ x, y int32 }
	a, _, _ := windowRect.Call(h, uintptr(unsafe.Pointer(&outer)))
	b, _, _ := clientRect.Call(h, uintptr(unsafe.Pointer(&client)))
	c, _, _ := toScreen.Call(h, uintptr(unsafe.Pointer(&origin)))
	if a*b*c != 0 {
		left, top = int(origin.x-outer.l), int(origin.y-outer.t)
		right, bottom = int(outer.r-origin.x-client.r), int(outer.b-origin.y-client.b)
	}
	return
}

// GLFW can initially place an oversized window outside the desktop.
// Inspect the actual client, not raylib's cached requested position.
// This runs once, before applying the saved fullscreen mode.
func (s *graphicsWindow) recoverStartup() {
	h := uintptr(rl.GetWindowHandle())
	if h == 0 {
		return
	}
	if iconic, _, _ := windowUser32.NewProc("IsIconic").Call(h); iconic != 0 {
		rl.RestoreWindow()
	}
	if visible, _, _ := windowUser32.NewProc("IsWindowVisible").Call(h); visible == 0 {
		windowUser32.NewProc("ShowWindow").Call(h, 5) // SW_SHOW
	}
	var origin struct{ X, Y int32 }
	var bounds windows.Rect
	ok, _, _ := toScreen.Call(h, uintptr(unsafe.Pointer(&origin)))
	valid, _, _ := clientRect.Call(h, uintptr(unsafe.Pointer(&bounds)))
	if ok == 0 || valid == 0 {
		return
	}
	w := displayWindow{x: int(origin.X), y: int(origin.Y), width: int(bounds.Right), height: int(bounds.Bottom)}
	// Use the nearest work area even for a disconnected monitor. Avoid
	// passing a wrapped right or bottom edge through MonitorFromRect.
	r := image.Rect(w.x, w.y, w.x+max(1, w.width), w.y+max(1, w.height))
	if r.Max.X > 1<<31-1 || r.Max.Y > 1<<31-1 {
		r = image.Rect(0, 0, 1, 1)
	}
	area, l, t, right, b := s.desktop.workArea(r)
	fixed := recoverClient(w, area, l, t, right, b)
	if fixed.width != w.width || fixed.height != w.height {
		rl.SetWindowSize(fixed.width, fixed.height)
	}
	if fixed.x != w.x || fixed.y != w.y {
		rl.SetWindowPosition(fixed.x, fixed.y)
	}
}
