package setupui

import (
	"reflect"

	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestPresetMatchesManualSelections(t *testing.T) {
	for _, modern := range []bool{false, true} {
		manual, preset := uiUI(t), uiUI(t)
		for _, u := range []*UI{manual, preset} {
			cfg := &u.Doc.Config
			cfg.WindowWidth, cfg.WindowHeight = 1280, 1024
			cfg.Fullscreen, cfg.SimplifiedFields, cfg.DrawFPSCPU = true, true, true
			cfg.Runtime.SimulationResolution = "1280x1024"
			cfg.Runtime.PresentationMode = "smooth"
			if modern {
				cfg.Runtime.PresentationMode = "stepped"
			}
			cfg.GPU.OpenGL, cfg.GPU.Legacy = false, false
			cfg.Runtime.FloatingGeometry = !modern
			cfg.Runtime.PresentationFPS = 37
			u.open("graphics")
		}
		key, size, id := "1", "320x200", "legacy_defaults"
		if modern {
			key, size, id = "2", "640x480", "modern_defaults"
		}
		selectResolution(t, manual, key, size)
		manual.activate(settingRow(t, manual, "presentation"))
		manual.activate(settingRow(t, manual, "renderer"))
		if !modern {
			manual.activate(settingRow(t, manual, "renderer")) // step across the second GL variant
			manual.activate(settingRow(t, manual, "renderer"))
		}
		preset.activate(settingRow(t, preset, id))
		preset.App.GetFocus().InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), preset.focusForTest)
		if !reflect.DeepEqual(manual.Doc.Config, preset.Doc.Config) {
			t.Fatalf("modern=%t: manual %+v preset %+v", modern, manual.Doc.Config.Runtime, preset.Doc.Config.Runtime)
		}
	}
}

func (u *UI) focusForTest(p tview.Primitive) { u.App.SetFocus(p) }

func selectResolution(t *testing.T, u *UI, key, size string) {
	t.Helper()
	row := settingRow(t, u, "render_scale")
	u.activate(row)
	list := u.App.GetFocus().(*tview.List)
	choices := u.settings[row].Choices
	for i, k := range choices {
		if k != key {
			continue
		}
		list.SetCurrentItem(i)
		list.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), u.focusForTest)
		if got := u.Doc.Config.Runtime.SimulationResolution; got != size {
			t.Fatalf("resolution key %q gave %q, want %q", key, got, size)
		}
		return
	}
	t.Fatalf("resolution key %q absent from %v", key, choices)
}
