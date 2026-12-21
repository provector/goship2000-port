//go:build !headless

package menus

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/navigation"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/internal/atmosphere"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGraphicsDeferredCheckpoint(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, configuration.Filename)
	cfg := configuration.DefaultConfig()
	c := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{}, Atmosphere: cfg.Atmosphere}
	o := WindowOptions{FrontEnd: c, Runtime: cfg.Runtime, GPU: cfg.GPU, AppDirectory: dir, InstallDirectory: dir}
	var w graphicsWindow
	g := &graphicsOptions{gpu: o.GPU}
	g.draft.runtime = o.Runtime
	g.original = g.draft
	if err := g.draft.runtime.SetResolution("1600x1200"); err != nil {
		t.Fatal(err)
	}
	g.draft.meter = true
	g.draft.runtime.PresentationMode = "smooth"
	g.draft.runtime.PresentationFPS = 47
	g.choseRenderer = true
	g.gpu.OpenGL = true
	g.draft.runtime.Distance.Terrain = 8
	g.draft.runtime.Distance.Objects = 7
	g.gpu.MapTerrain = true
	p := &pendingGraphics{}
	if !p.accept(g, o.GPU) {
		t.Fatal("unchanged")
	}
	w.accepted = p
	// Merge a subsequent Ctrl+O confirmation. Neither a transient renderer
	// nor temporary visibility/weather forcing belongs in the saved document.
	g = &graphicsOptions{gpu: o.GPU}
	g.openDebug(c)
	g.air.Force = "Poor"
	g.air.Profiles = atmosphere.Trials()
	g.air.Profiles[1].Maximum = 33
	g.gpu.Weather.Mode = "Combined"
	g.gpu.Weather.Force = "Snow"
	g.chosePattern = true
	g.gpu.PatternMotion = "Wind Cycle"
	p.accept(g, o.GPU)
	if err := w.flush(o, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("wrote in flight")
	}
	c.Rendering.GPS = &navigation.GPS{}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	if w.flush(o, false) == nil || w.accepted == nil {
		t.Fatal("failed write lost")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if w.flush(o, false) != nil || w.accepted == nil {
		t.Fatal("retried per frame")
	}
	doc, e := configuration.InitializePlayerAt(file, dir)
	if e != nil {
		t.Fatal(e)
	}
	doc.Config.LegacyCopyProtection = true
	if e = doc.Save(); e != nil {
		t.Fatal(e)
	}
	if e = w.flush(o, true); e != nil {
		t.Fatal(e)
	}
	d, e := configuration.LoadAt(file, dir)
	if e != nil {
		t.Fatal(e)
	}
	x := d.Config
	if w.accepted != nil || !x.LegacyCopyProtection || !x.GPU.OpenGL || x.GPU.PatternIndex() != 1 || !x.DrawFPSCPU || x.GPU.Weather.Mode != "Combined" || x.GPU.Weather.Force == "Snow" || x.Runtime.PresentationFPS != 47 || x.Runtime.Distance.Objects != 7 || !x.GPU.MapTerrain || x.Runtime.SimulationResolution != "1600x1200" || x.Atmosphere.Force == "Poor" || x.Atmosphere.Independent()[1].Maximum != 33 {
		t.Fatal(x.GPU, x.Atmosphere, x.Runtime)
	}
	if new(pendingGraphics).accept(&graphicsOptions{}, configuration.GraphicsDevice{}) {
		t.Fatal("unchanged")
	}
}

func TestGraphicsTemporaryModeGainPersistence(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, configuration.Filename)
	doc, err := configuration.InitializePlayerAt(file, dir)
	if err != nil {
		t.Fatal(err)
	}
	o := WindowOptions{AppDirectory: dir, InstallDirectory: dir}
	doc.Config.GPU.Weather = atmosphere.Original()
	doc.Config.GPU.Weather.Mode = "Combined"
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	old := doc.Config.GPU
	old.Weather.Mode = "Enhanced"
	old.Weather.Force = "Rain"
	g := graphicsOptions{gpu: old}
	g.page = debugWeather
	g.row = 2
	g.debugAdjust(-1)
	g.row = 6
	for range 55 {
		g.debugAdjust(-1)
	}
	var update pendingGraphics
	if !update.accept(&g, old) {
		t.Fatal("gain not accepted")
	}
	if err := update.save(o); err != nil {
		t.Fatal(err)
	}
	after, err := configuration.LoadAt(file, dir)
	if err != nil {
		t.Fatal(err)
	}
	w := after.Config.GPU.Weather
	if w.RainTrim != -50 || w.Mode != "Combined" || w.Gains("Rain")[0] != 196 || w.Gains("Fog")[0] != 200 || w.Force == "Rain" {
		t.Fatal(w)
	}
}

func TestGraphicsForceVisibilityIsEditTarget(t *testing.T) {
	c := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{}, Atmosphere: atmosphere.Defaults()}
	g := &graphicsOptions{}
	g.openDebug(c)
	g.row = 1
	g.debugAction()
	if labels, _, _ := g.debugRows(); len(labels) != 1 || g.airIndex() != -1 {
		t.Fatal("unresolved profile exposed")
	}
	g.move(1)
	if g.row != 0 {
		t.Fatal("disabled adjustment selected")
	}
	g.row = 1
	g.debugAdjust(1)
	if g.air != c.Atmosphere {
		t.Fatal("unresolved edit")
	}
	c.Rendering.visibility = render3d.Limited
	g.openDebug(c)
	g.row = 1
	g.debugAction()
	labels, values, _ := g.debugRows()
	if len(labels) != 7 || labels[1] != "FADE START" || values[0] != "Automatic (Limited)" || values[2] != "3.072 km" {
		t.Fatal(labels, values)
	}
	expected := atmosphere.Trials()
	g.row = 3
	g.debugAdjust(-1)
	expected[2].Maximum--
	for i, name := range atmosphere.Names {
		g.row = 0
		g.debugAdjust(1)
		g.previewAir(c, g.air)
		_, values, levels := g.debugRows()
		if g.airIndex() != i || values[0] != name || levels[3] != int(expected[i].Maximum) || c.Rendering.visibilityForTerrain(8) != render3d.Visibility(i+1) {
			t.Fatal(name, values)
		}
		g.row = 3
		g.debugAdjust(-1)
		expected[i].Maximum--
		if g.air.Independent() != expected {
			t.Fatal(name, g.air)
		}
	}
	g.row = 0
	g.debugAdjust(1)
	g.row = 5
	if !g.debugAction() {
		t.Fatal("reset")
	}
	expected[2] = atmosphere.Trials()[2]
	if g.air.Independent() != expected || g.air.Force != "Automatic" {
		t.Fatal("reset target", g.air)
	}
	g.row = 0
	g.debugAdjust(-1)
	var update pendingGraphics
	if !update.accept(g, configuration.GraphicsDevice{}) || update.air.Force != "Automatic" || update.air.Independent() != expected {
		t.Fatal("deferred save lost edits or leaked force")
	}
	g.previewAir(c, g.air)
	w := graphicsWindow{menu: g}
	w.restoreRuntime(&WindowOptions{FrontEnd: c}, func(int32) {})
	if c.Atmosphere != g.opening || c.Rendering.atmosphere != g.opening {
		t.Fatal("partial cancellation")
	}
}

func TestSurfaceDeferredRestart(t *testing.T) {
	const key = "GOSHIP_SURFACE_TEST_DIR"
	v := surfaceStart(configuration.Config{}, true)
	v.ground.Mode = "Off"
	v.ground.Altitude = 0
	v.ground.Percent = 0
	v.ground.Disabled = true
	v.water.Range = 0
	v.water.Motion = true
	v.water.Percent = 0
	if dir := os.Getenv(key); dir != "" {
		doc, e := configuration.LoadAt(filepath.Join(dir, configuration.Filename), dir)
		if e != nil {
			t.Fatal(e)
		}
		if got := surfaceStart(doc.Config, true); got != v || !doc.Config.LegacyCopyProtection {
			t.Fatal(got)
		}
		return
	}
	dir := t.TempDir()
	file := filepath.Join(dir, configuration.Filename)
	doc, e := configuration.InitializePlayerAt(file, dir)
	if e != nil {
		t.Fatal(e)
	}
	doc.Config.LegacyCopyProtection = true
	if e = doc.Save(); e != nil {
		t.Fatal(e)
	}
	c := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{}}
	o := WindowOptions{FrontEnd: c, AppDirectory: dir, InstallDirectory: dir}
	var w graphicsWindow
	for _, page := range []int{debugGround, debugWater} {
		g := &graphicsOptions{}
		g.page = page
		g.surfacePreview = v
		g.surfacePreview.original = true
		g.row = 1
		now := time.Now()
		g.barKeys([]int32{rl.KeyRight}, now, true, false, true)
		if len(g.barKeys(nil, now.Add(time.Second), true, false, true)) == 0 {
			t.Fatal("repeat")
		}
		if g.debugAction() {
			t.Fatal("Enter intercepted")
		}
		w.menu = g
		w.confirm(&o)
		if w.accepted == nil || w.flush(o, false) != nil {
			t.Fatal("not deferred")
		}
		d, e := configuration.LoadAt(file, dir)
		if e != nil || d.Config.GroundDetail.Mode != "" || d.Config.WaterDetail.Mode != "" {
			t.Fatal("premature save", e)
		}
	}
	c.Rendering.GPS = &navigation.GPS{}
	if e := w.flush(o, false); e != nil || w.accepted != nil {
		t.Fatal("GPS", e)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSurfaceDeferredRestart$")
	cmd.Env = append(os.Environ(), key+"="+dir)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
}
