//go:build !headless

package menus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/navigation"
	"gunship2000-assets/internal/userpack"
)

// Measure settings.json itself as well as the decoded startup state. A
// read-time fallback alone could otherwise hide a bad deferred write.
func TestWindowPresetOwnership(t *testing.T) {
	const windows = runtime.GOOS == "windows"
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	d, err := configuration.InitializePlayerAt(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.WindowWidth, d.Config.WindowHeight = 800, 600
	d.Config.MusicVolume = 37
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	read := func(w, h int, mode configuration.WindowMode) configuration.Config {
		t.Helper()
		raw, e := userpack.ReadConfig(dir, "settings.json")
		if e != nil {
			t.Fatal(e)
		}
		var c configuration.Config
		if e = json.Unmarshal(raw, &c); e != nil {
			t.Fatal(e)
		}
		if c.WindowWidth != w || c.WindowHeight != h || c.WindowMode() != mode || c.MusicVolume != 37 {
			t.Fatalf("got %dx%d mode %v music %d, want %dx%d mode %v music 37", c.WindowWidth, c.WindowHeight, c.WindowMode(), c.MusicVolume, w, h, mode)
		}
		return c
	}
	c := d.Config
	f := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{}}
	o := WindowOptions{AppDirectory: dir, InstallDirectory: dir, FrontEnd: f}
	client := displayWindow{width: 913, height: 647}
	menu := func(w displayWindow) *graphicsOptions {
		prefs := displayPreferences{runtime: c.Runtime, window: w}
		return &graphicsOptions{original: prefs, draft: prefs, gpu: c.GPU, row: 3}
	}
	g := menu(client)
	var p pendingGraphics
	if p.accept(g, c.GPU) {
		t.Fatal("manual resize created a pending edit")
	}
	g.draft.meter = true
	p.accept(g, c.GPU)
	s := graphicsWindow{accepted: &p, windowed: client}
	flush := func(exit bool) {
		t.Helper()
		if e := s.flush(o, exit); e != nil {
			t.Fatal(e)
		}
		if s.windowed != client {
			t.Fatal("flush touched live dimensions")
		}
	}
	flush(false)
	if read(800, 600, 0).DrawFPSCPU {
		t.Fatal("write during flight")
	}
	f.Rendering.GPS = &navigation.GPS{}
	flush(false)
	if !read(800, 600, 0).DrawFPSCPU {
		t.Fatal("lost unrelated change")
	}
	f.Rendering.GPS = nil

	// Numeric selection constrained by the desktop, then another drag
	// (even to an exact preset) before the next flush.
	g = menu(client)
	g.cycle(1)
	if g.windowCursor != "640x480" {
		t.Fatal(g.windowCursor)
	}
	g.draft.window.width, g.draft.window.height = 570, 428
	s.accepted = &pendingGraphics{}
	s.accepted.accept(g, c.GPU)
	later := menu(displayWindow{width: 1280, height: 1024})
	if e := later.draft.runtime.SetResolution("1600x1200"); e != nil {
		t.Fatal(e)
	}
	s.accepted.accept(later, c.GPU)
	read(800, 600, 0)
	flush(true)
	w, h := 570, 428
	if windows {
		w, h = 640, 480
	}
	if read(w, h, 0).Runtime.SimulationResolution != "1600x1200" {
		t.Fatal("internal resolution lost")
	}

	// A fullscreen choice after accepting a pending preset must not
	// overwrite that preset with the temporary return rectangle.
	g = menu(displayWindow{width: 800, height: 600})
	g.cycle(1)
	p = pendingGraphics{}
	p.accept(g, c.GPU)
	g = menu(client)
	g.cycle(-1)
	if g.draft.window.mode != configuration.FullScreen {
		t.Fatal(g.windowCursor)
	}
	p.accept(g, c.GPU)
	s.accepted = &p
	flush(true)
	w, h = 913, 647
	if windows {
		w, h = 1024, 768
	}
	read(w, h, configuration.FullScreen)
	for range 2 {
		next, e := configuration.InitializePlayerAt(path, dir)
		if e != nil {
			t.Fatal(e)
		}
		if next.Config.WindowWidth != w || next.Config.WindowHeight != h || next.Config.WindowMode() != configuration.FullScreen {
			t.Fatal("restart changed saved mode")
		}
	}
	// No pending size. Entering borderless from a dragged client that
	// matches a different preset still owns only the mode on Windows.
	g = menu(displayWindow{width: 1600, height: 1200})
	g.windowChosen = true
	g.windowCursor = configuration.BorderlessLabel
	g.draft.window.mode = configuration.Borderless
	p = pendingGraphics{}
	p.accept(g, c.GPU)
	if err = p.save(o); err != nil {
		t.Fatal(err)
	}
	if !windows {
		w, h = 1600, 1200
	}
	read(w, h, configuration.Borderless)
}

func TestWindowPresetUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	c := configuration.DefaultConfig()
	c.WindowWidth, c.WindowHeight = 800, 768 // valid components, invalid pair
	c.MusicVolume = 37
	c.SetWindowMode(configuration.Borderless)
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "config.cfg"), b, 0600); e != nil {
		t.Fatal(e)
	}
	w, h := 800, 768
	if runtime.GOOS == "windows" {
		w, h = configuration.DefaultWindowWidth, configuration.DefaultWindowHeight
	}
	for range 2 {
		d, e := configuration.InitializePlayerAt(path, dir)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := userpack.ReadConfig(dir, "settings.json")
		if e != nil {
			t.Fatal(e)
		}
		var disk configuration.Config
		if e = json.Unmarshal(raw, &disk); e != nil {
			t.Fatal(e)
		}
		for _, v := range []configuration.Config{disk, d.Config} {
			if v.WindowWidth != w || v.WindowHeight != h || v.WindowMode() != configuration.Borderless || v.MusicVolume != 37 {
				t.Fatalf("restored %dx%d %v", v.WindowWidth, v.WindowHeight, v.WindowMode())
			}
		}
	}
	d, e := configuration.Load(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, size := range (configuration.GraphicsDevice{OpenGL: true}).Sizes(configuration.WindowResolutions()) {
		if e = d.Config.SetWindowChoice(size); e != nil {
			t.Fatal(e)
		}
		if e = d.Save(); e != nil {
			t.Fatal(e)
		}
		d, e = configuration.InitializePlayerAt(path, dir)
		if e != nil {
			t.Fatal(e)
		}
		w, h = d.Config.WindowWidth, d.Config.WindowHeight
		if configuration.Windowed.Label(w, h) != size {
			t.Fatal(size, w, h)
		}
		d.Config.WindowWidth, d.Config.WindowHeight = 913, 647
		if e = d.Save(); e != nil {
			t.Fatal(e)
		}
		if runtime.GOOS == "windows" && (d.Config.WindowWidth != w || d.Config.WindowHeight != h) {
			t.Fatal("lost valid pair", size)
		}
	}
}
