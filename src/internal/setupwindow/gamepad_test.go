package setupwindow

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
	"gunship2000-assets/internal/sdlruntime"
)

func TestMappedVirtualDevices(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := sdlruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer sdlruntime.Close(lib)
	var a api
	if err = a.bind(lib); err != nil {
		t.Fatal(err)
	}
	pads := openPads(lib, &a)
	if pads == nil {
		t.Fatal("SDL gamepad API unavailable")
	}
	defer pads.shutdown(&a)
	var attach func(int32, int32, int32, int32) int32
	var detach func(int32) int32
	var open func(int32) uintptr
	var closeJoy func(uintptr)
	var set func(uintptr, int32, uint8) int32
	var update func()
	for _, fn := range []struct {
		name string
		dst  any
	}{
		{"JoystickAttachVirtual", &attach}, {"JoystickDetachVirtual", &detach}, {"JoystickSetVirtualButton", &set},
		{"JoystickOpen", &open}, {"JoystickClose", &closeJoy}, {"JoystickUpdate", &update},
	} {
		addr, err := sdlruntime.Symbol(lib, "SDL_"+fn.name)
		if err != nil {
			t.Fatal(err)
		}
		purego.RegisterFunc(fn.dst, addr)
	}
	stick := attach(4, 4, 15, 1)
	if stick < 0 {
		t.Fatal(a.lastError())
	}
	defer detach(stick)
	pad := attach(1, 6, 15, 1)
	if pad < 0 {
		t.Fatal(a.lastError())
	}
	// Remove our synthetic devices only. Other connected hardware can coexist.
	stickID, id := pads.instance(stick), pads.instance(pad)
	js := open(pad)
	if js == 0 {
		t.Fatal(a.lastError())
	}
	set(js, 0, 1)
	update()
	found := false
	for _, p := range pads.poll() {
		if p.Instance == stickID {
			t.Fatal("flight stick admitted for navigation")
		}
		if p.Instance == id {
			found = true
			if p.Buttons&1 == 0 {
				t.Fatal("mapped A press unavailable")
			}
		}
	}
	if !found {
		t.Fatal("virtual standard gamepad missing")
	}
	closeJoy(js)
	if detach(pad) != 0 {
		t.Fatal(a.lastError())
	}
	for _, p := range pads.poll() {
		if p.Instance == id {
			t.Fatal("disconnected device persisted")
		}
	}
	if _, ok := pads.handles[id]; ok {
		t.Fatal("unplugged handle retained")
	}
}
