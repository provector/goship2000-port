//go:build !headless

package menus

import (
	"fmt"
	"gunship2000-assets/game/configuration"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Opt-in production-input wrapper with an actual accepted Longbow Training
// mission. External XTest events enter raylib normally; no target, camera pose
// or contact row is supplied/overridden by this test.
func TestConnectedMastInput(t *testing.T) {
	out := os.Getenv("GS2000_L2_NATIVE_MAST")
	if out == "" {
		t.Skip("explicit disposable connected output required")
	}
	if err := os.Mkdir(out, 0755); err != nil {
		t.Fatal(err)
	}
	scale := 1
	if raw := os.Getenv("GS2000_L2_NATIVE_MAST_SCALE"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || (v != 1 && v != 2) {
			t.Fatal("GS2000_L2_NATIVE_MAST_SCALE must be1 or2")
		}
		scale = v
	}
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	options := configuration.Defaults()
	options.SimulationRenderScale = scale
	if mode := os.Getenv("GS2000_L2_NATIVE_MAST_PRESENTATION_MODE"); mode != "" {
		options.PresentationMode = mode
	}
	if err := options.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Runtime = options
	p := c.Rendering
	p.Scene.RenderScale = scale
	p.Frame = make([]byte, p.Scene.TargetPixels())
	p.worldFrame = make([]byte, p.Scene.TargetPixels())
	p.presentation.mode = options.PresentationMode
	p.resetPresentation()
	before := c.Store.State().Revision
	missionHash := c.Mission.Data.ObjectHash
	if err := writeDevelopmentCheckpoint(out, 0, c); err != nil {
		t.Fatal(err)
	}
	if err := RunOfficeWindow(c.Office, WindowOptions{Runtime: options, FrontEnd: c, Development: true, Width: 960, Height: 720, TickRate: 70, SmokeFrames: 1000, CaptureDirectory: filepath.Join(out, "checkpoints")}); err != nil {
		t.Fatal(err)
	}
	if err := writeDevelopmentCheckpoint(out, 1000, c); err != nil {
		t.Fatal(err)
	}
	if c.Store.State().Revision != before || c.Mission.Data.ObjectHash != missionHash {
		t.Fatal("physical view/target input mutated persistent state or regenerated mission")
	}
	if p.ViewControls.Mode != 7 || p.Cockpit.CameraMode != 7 || p.Scene.Scale() != scale {
		t.Fatalf("physical F2/reentry not retained: mode%d camera%d scale%d", p.ViewControls.Mode, p.Cockpit.CameraMode, p.Scene.Scale())
	}
	if p.Flight.Avionics.Target == 0 {
		t.Fatal("physical Backspace did not acquire a naturally available contact; no target override permitted")
	}
	if p.GPS != nil || c.sceneConfirmationPresented() {
		t.Fatal("probe left a modal open")
	}
	fmt.Printf("L2 native Longbow mast: scale%d target%d retained; revision%d unchanged; mission%s\n", scale, p.Flight.Avionics.Target, before, missionHash)
}

// Exercise the same R12 contact bank and logical boundaries without a window.
// A natural automatic lock is possible. Only Selector 2 advances the manual search.
func TestMastTargetSelector(t *testing.T) {
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	defer c.AbandonFilmRecording()
	var fire flightCommandInput
	fire.SampleAt(0, Actions{Enter: true, Selector1: true})
	fire.NextAt(0)
	if len(fire.TakeAux()) != 0 {
		t.Fatal("Enter produced a target command")
	}
	var before uint16
	for i := range 175 {
		var a Actions
		switch i {
		case 5:
			a.ViewKey = 2
		case 15:
			a.Enter = true
			a.Selector1 = true
		case 80:
			a.Backspace = true
			a.Selector2 = true
		}
		if err := c.Handle(a); err != nil {
			t.Fatal(err)
		}
		if err := c.AdvanceRendering(.10); err != nil {
			t.Fatal(err)
		}
		p := c.Rendering
		if i == 79 {
			before = p.Flight.Avionics.Target
			if p.Cockpit.CameraMode != 7 {
				t.Fatal("mast not active")
			}
		}
		if i == 82 {
			t.Log("manual selection", before, p.Flight.Avionics.Target)
			if p.Flight.Avionics.Target == before {
				t.Fatal("manual selector ignored")
			}
		}
	}
	if c.Rendering.Flight.Avionics.Target == 0 {
		t.Fatal("target selector did not acquire")
	}
}
