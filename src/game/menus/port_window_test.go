//go:build !headless

package menus

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/configuration"
)

// Exercise the window's key queue, including the deferred upload handshake.
// Run in a focused native window with GS2000_TEST_PORT_WINDOW=1.
func TestPortWindowKeys(t *testing.T) {
	if os.Getenv("GS2000_TEST_PORT_WINDOW") != "1" {
		t.Skip("requires focused desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.InitWindow(640, 480, "Port Settings input test")
	defer rl.CloseWindow()
	for i := 0; i < 100 && !rl.IsWindowFocused(); i++ {
		rl.PollInputEvents()
		time.Sleep(10 * time.Millisecond)
	}
	if !rl.IsWindowFocused() {
		t.Fatal("window not focused")
	}
	for _, renderer := range configuration.Renderers() {
		t.Run(renderer, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, configuration.Filename)
			d, _, err := configuration.Initialize(path)
			if err != nil {
				t.Fatal(err)
			}
			c := d.Config
			if err = c.GPU.Select(&c.Runtime, renderer); err != nil {
				t.Fatal(err)
			}
			c.Runtime.SetGPSSpeed(6)
			d.Config = c
			if err = d.Save(); err != nil {
				t.Fatal(err)
			}
			for row := 0; row < 8; row++ {
				for _, change := range []bool{false, true} {
					f := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{}, Runtime: c.Runtime, ModernVisibility: c.ModernVisibility, ModernLongbow: c.ModernLongbow, Atmosphere: c.Atmosphere}
					o := WindowOptions{AppDirectory: dir, InstallDirectory: dir, FrontEnd: f, Port: c, GPU: c.GPU, Runtime: c.Runtime}
					w := graphicsWindow{mode: configuration.Windowed}
					press := func(keys ...int32) {
						t.Helper()
						blocked, msg := w.input(&o, keys, false, false, false, nil)
						if !blocked || msg != "" {
							t.Fatalf("row %d keys %v blocked %v %s", row, keys, blocked, msg)
						}
						if w.confirmAfterUpload {
							if msg = w.confirm(&o); msg != "" {
								t.Fatal(msg)
							}
						}
					}
					open := func() {
						press(rl.KeyLeftControl, rl.KeyO)
						if w.menu == nil || w.menu.page != portPage {
							t.Fatal("Ctrl+O")
						}
					}
					open()
					for i := 0; i < row; i++ {
						press(rl.KeyDown)
					}
					if w.menu.row != row {
						t.Fatal("navigation", row)
					}
					if change {
						press(rl.KeyRight)
					}
					want := w.menu.edit
					if change {
						press(rl.KeyKpEnter)
					} else {
						press(rl.KeyEnter)
					}
					if w.menu != nil {
						t.Fatalf("Enter left PORT SETTINGS open on row %d (edited %v)", row, change)
					}
					if o.Runtime != want.Runtime || o.GPU != want.GPU {
						t.Fatal("lost edit", row)
					}
					if blocked, _ := w.input(&o, nil, false, false, false, nil); blocked {
						t.Fatal("input not returned")
					}
					if row != 2 || !change {
						continue
					}
					if w.accepted == nil || o.Runtime.GPSSpeed() != 7 {
						t.Fatal("pending GPS speed")
					}
					open()
					press(rl.KeyDown, rl.KeyDown)
					if w.menu.edit.Runtime.GPSSpeed() != 7 {
						t.Fatal("reopen")
					}
					press(rl.KeyRight, rl.KeyEscape)
					if w.menu != nil || o.Runtime.GPSSpeed() != 7 {
						t.Fatal("cancel")
					}
					check := func(want int) {
						saved, err := configuration.Load(path)
						if err != nil {
							t.Fatal(err)
						}
						if int(saved.Config.Runtime.GPSSpeed()) != want {
							t.Fatal("stored GPS speed", saved.Config.Runtime.GPSSpeed(), want)
						}
					}
					check(6)
					if err = w.accepted.save(o); err != nil {
						t.Fatal(err)
					}
					check(7)
				}
			}
		})
	}
}
