package menus

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	gamestate "gunship2000-assets/game/state"
)

func TestArmamentsKeyboardSelectors(t *testing.T) {
	for _, key := range []struct {
		name string
		set  func(*Buttons)
	}{
		{"Space", func(b *Buttons) { b.Space = true }},
		{"Enter", func(b *Buttons) { b.Enter = true }},
	} {
		t.Run(key.name, func(t *testing.T) {
			c := authoredUIController(t)
			state := c.Store.State()
			state.SelectedPilot().MissionType = gamestate.MissionFlight
			if err := c.Store.Commit(state); err != nil {
				t.Fatal(err)
			}
			if err := c.RefreshOffice(); err != nil {
				t.Fatal(err)
			}
			readyMission(t, c)
			if err := c.openOutfit(); err != nil {
				t.Fatal(err)
			}
			var input windowInput
			viewport := Viewport{Width: 320, Height: 200}
			row := Buttons{X: 45, Y: 40, Inside: true}
			step := func(b Buttons) {
				t.Helper()
				act(t, c, input.ReadViewport(b, viewport))
			}
			press := func() { b := row; key.set(&b); step(b) }
			moveEnd := func() { step(row); b := row; b.MenuEnd = true; step(b); step(row) }
			step(row)
			c.Mission.Outfit.Message = "Previous response"
			back := row
			back.Backspace = true
			step(back)
			if c.Screen != ScreenOutfit || c.Mission.Outfit.Message != "" {
				t.Fatal("Backspace did not take the existing Selector #2 route")
			}
			step(row)
			press()
			if c.Screen != ScreenOrdnance || c.Mission.Ordnance.Slot != 0 {
				t.Fatal("Selector #1 did not open player armaments")
			}
			v := c.Mission.Ordnance
			press()
			if len(v.stack) != 1 {
				t.Fatal("held key carried from Outfit into armaments")
			}
			step(row)
			press()
			if len(v.stack) != 2 || v.stack[1].Kind != "fits" {
				t.Fatal("Selector #1 did not open the highlighted weapons menu")
			}
			working := v.Working
			press()
			if v.Working != working || len(v.stack) != 2 {
				t.Fatal("held key selected a weapon in the newly opened menu")
			}
			step(back)
			if v.Working != working || len(v.stack) != 2 {
				t.Fatal("Backspace activated or cancelled the weapons menu")
			}
			press()
			if v.Working == working || len(v.stack) != 2 {
				t.Fatal("fresh Selector #1 did not apply the highlighted weapon choice")
			}
			moveEnd()
			press()
			if len(v.stack) != 1 {
				t.Fatal("failed to return from the weapons menu")
			}
			moveEnd()
			press()
			if c.Screen != ScreenOutfit {
				t.Fatal("failed to ACCEPT armaments")
			}
			row.X, row.Y = 263, 182
			step(row)
			press()
			if c.Screen != ScreenBriefing {
				t.Fatal("failed to return to briefing")
			}
		})
	}
}

func TestOrdnanceRowSelectorActualControllerRoundTrip(t *testing.T) {
	c := missionController(t)
	readyMission(t, c)
	if err := c.openOutfit(); err != nil {
		t.Fatal(err)
	}
	if c.Screen != ScreenOrdnance {
		t.Fatal(c.Screen)
	}
	v := c.Mission.Ordnance
	beforeSave := c.Store.State()
	beforeRows := append([][36]byte(nil), c.Mission.ReadinessRows...)
	beforeMission := c.Mission.Data
	beforeObjects := beforeMission.ObjectHash
	var input windowInput
	viewport := Viewport{Width: 320, Height: 200}
	step := func(b Buttons) {
		t.Helper()
		if err := c.Handle(input.ReadViewport(b, viewport)); err != nil {
			t.Fatal(err)
		}
	}
	baseline := Buttons{X: 300, Y: 100, Inside: true}
	step(baseline)
	first, y := v.Hover, v.rowPointer.y
	left := baseline
	left.LeftMouse = true
	step(left)
	if len(v.stack) != 2 {
		t.Fatal("fixed-column click did not activate current row")
	}
	step(baseline)
	up := baseline
	up.MenuBackTab = true
	step(up)
	if v.Choices[v.Hover].Action != "back" {
		t.Fatal("nested ShiftTab wrap")
	}
	step(baseline)
	space := baseline
	space.Space = true
	step(space)
	if len(v.stack) != 1 || v.Hover != first || v.rowPointer.y != y {
		t.Fatal("nested return did not restore selected row")
	}
	step(baseline)
	right := baseline
	right.RightMouse = true
	step(right)
	if len(v.stack) != 1 {
		t.Fatal("Selector2 unexpectedly activated ordnance")
	}
	step(baseline)
	quit := baseline
	quit.AltQ = true
	step(quit)
	if c.Screen != ScreenQuit {
		t.Fatal(c.Screen)
	}
	cancel := baseline
	cancel.Escape = true
	step(cancel)
	if c.Screen != ScreenOrdnance || v.rowPointer.y != y {
		t.Fatal("quit cancellation lost row")
	}
	step(baseline)
	if v.rowPointer.y != y {
		t.Fatal("modal resume applied stale pointer delta")
	}
	frame := c.Frame(true)
	if !bytes.Equal(frame, c.Frame(true)) {
		t.Fatal("drawing changed row/description")
	}
	if output := os.Getenv("GS2000_J_ORDNANCE_OUTPUT"); output != "" {
		if err := os.Mkdir(output, 0755); err != nil {
			t.Fatal(err)
		}
		image, err := c.RenderRGBA(true)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(output, "ordnance-row-selector.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, image); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		doc := map[string]any{"level": "Native controller composition with prepared source assets; not a connected-window/original runtime witness", "aircraft": v.Working[0], "scene": v.Mission.Scene, "hover": v.Hover, "cursor_x": ordnanceSelectorX, "cursor_y": v.rowPointer.y, "raw_x": c.pointerX, "raw_y": c.pointerY, "frame_bytes": len(frame), "object_hash": beforeObjects}
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(output, "case.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	step(up)
	step(baseline)
	step(space)
	if c.Screen != ScreenBriefing {
		t.Fatal("ACCEPT did not return through normal guard", c.Screen, v.Message)
	}
	if c.Mission.Data != beforeMission || c.Mission.Data.ObjectHash != beforeObjects || !reflect.DeepEqual(beforeSave, c.Store.State()) || !reflect.DeepEqual(beforeRows, c.Mission.ReadinessRows) {
		t.Fatal("cursor/menu round trips changed mission, equipment or persistent state")
	}
	if c.Office.PointerX != baseline.X || c.Office.PointerY != baseline.Y {
		t.Fatal("other screen did not retain ordinary free pointer coordinates")
	}
}
