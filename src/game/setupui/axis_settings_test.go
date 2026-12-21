package setupui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/controllers"
	"strings"
	"testing"
)

func TestAxisDraftConflictThresholdAndReopen(t *testing.T) {
	u := controllerUIForController(t)
	c := u.controllers
	u.openControllerEditor("basic")
	key := func(k tcell.Key) { u.App.GetInputCapture()(tcell.NewEventKey(k, 0, 0)) }
	enter := func(row int) {
		c.table.Select(row, 0)
		c.table.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { u.App.SetFocus(p) })
	}
	c.table.Select(4, 0)
	key(tcell.KeyHome)
	if n, ok := c.draft.Deadzones["flight.pitch"]; !ok || n != 0 {
		t.Fatal("explicit zero")
	}
	controllers.SetBinding(c.draft, "flight.yaw", controllers.Binding{Kind: "axis", Axis: 3})
	u.finishControllerEditor(true)
	u.Table.Select(4, 0)
	u.activate(4)
	c.table.Select(3, 0)
	key(tcell.KeyEnd)
	if c.draftThreshold != 95 {
		t.Fatal("threshold")
	}
	enter(4)
	s := c.snapshot
	s.States[0].Axes[0] = -1
	u.applyControllerSnapshot(s)
	if c.pending == nil {
		t.Fatal("missing full-axis conflict")
	}
	key(tcell.KeyEscape)
	if c.draft.Bindings["flight.yaw"].Kind != "axis" || c.draft.Bindings["split.yaw_left"].Kind != "" {
		t.Fatal("cancel lost binding")
	}
	s.States[0].Axes[0] = 0
	u.applyControllerSnapshot(s)
	enter(4)
	s.States[0].Axes[0] = -1
	u.applyControllerSnapshot(s)
	m := u.App.GetFocus()
	m.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { u.App.SetFocus(p) })
	if c.draft.Bindings["flight.yaw"].Kind != "" || c.draft.Bindings["split.yaw_left"].Control == nil {
		t.Fatal(c.draft.Bindings)
	}
	c.table.Select(4, 0)
	key(tcell.KeyRight)
	enter(axisSave)
	if e := u.saveSession(); e != nil {
		t.Fatal(e)
	}
	doc, e := controllers.Load(c.doc.Path)
	if e != nil {
		t.Fatal(e)
	}
	p := doc.Config.Profiles[doc.Config.Selected]
	if doc.Config.ButtonThreshold() != 95 || p.Deadzone("split.yaw_left") != 6 || p.Deadzones["flight.pitch"] != 0 || p.Bindings["split.yaw_left"].Control.Sign != -1 {
		t.Fatal(doc.Config)
	}
	u.Table.Select(4, 0)
	u.activate(4)
	c.table.Select(3, 0)
	key(tcell.KeyHome)
	enter(4)
	u.App.GetInputCapture()(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	if c.draft.Bindings["split.yaw_left"].Control != nil {
		t.Fatal("clear")
	}
	enter(2)
	if c.session.AxisButtonThreshold != 95 || c.session.Profiles[p.ID].Bindings["split.yaw_left"].Control == nil {
		t.Fatal("discard lost saved draft")
	}
}

func TestBasicAndAxisSlidersUseSoundVolumeAppearance(t *testing.T) {
	u := controllerUIForController(t)
	c := u.controllers
	u.Doc.Config.SoundEffectsVolume = 47
	u.open("sound")
	want := u.Table.GetCell(2, 1)
	u.open("controls")
	for i, id := range []string{"basic_controls", "advanced_controls", "advanced_axis"} {
		if u.settings[i+2].ID != id {
			t.Fatal("controller menu order")
		}
	}
	u.activate(2)
	u.setAxisLevel(4, 3, "flight.pitch", 47)
	assertMatch := func(cell *tview.TableCell) {
		t.Helper()
		if cell.Text != " 47% "+strings.TrimSuffix(want.Text, "  47%") || cell.Color != want.Color || cell.BackgroundColor != want.BackgroundColor || cell.Attributes != want.Attributes {
			t.Fatalf("slider appearance differs: %q vs %q", cell.Text, want.Text)
		}
	}
	assertMatch(c.table.GetCell(4, 3))
	u.finishControllerEditor(false)
	u.activate(4)
	u.setAxisLevel(4, 2, "split.yaw_left", 47)
	assertMatch(c.table.GetCell(4, 2))
}

func TestAxisRowKeyboardSelection(t *testing.T) {
	u := controllerUIForController(t)
	c := u.controllers
	key := func(k tcell.Key, ch rune) {
		t.Helper()
		event := u.App.GetInputCapture()(tcell.NewEventKey(k, ch, 0))
		if event != nil {
			u.App.GetFocus().InputHandler()(event, func(p tview.Primitive) { u.App.SetFocus(p) })
		}
	}
	u.openControllerEditor("basic")
	key(tcell.KeyDown, 0) // Wizard
	key(tcell.KeyDown, 0) // Pitch
	key(tcell.KeyTab, 0)
	key(tcell.KeyBacktab, 0)
	key(tcell.KeyRight, 0)
	key(tcell.KeyRune, ' ')
	if row, col := c.table.GetSelection(); row != 4 || col != 0 ||
		c.draft.Deadzone("flight.pitch") != 6 || !c.draft.Bindings["flight.pitch"].Invert {
		t.Fatalf("pitch row=%d col=%d, profile=%+v", row, col, c.draft)
	}
	key(tcell.KeyEnter, 0)
	if c.captureID != "flight.pitch" || c.capture == nil {
		t.Fatal("Enter should capture pitch")
	}
	key(tcell.KeyEscape, 0)
	u.finishControllerEditor(false)
	u.openControllerEditor("axis")
	key(tcell.KeyDown, 0)
	key(tcell.KeyRight, 0)
	key(tcell.KeyEnter, 0)
	if !u.popup || c.levelForm == nil || c.draftThreshold != 51 {
		t.Fatal("threshold row did not adjust or open numeric editor")
	}
	key(tcell.KeyEscape, 0)
	key(tcell.KeyDown, 0)
	key(tcell.KeyLeft, 0)
	if row, col := c.table.GetSelection(); row != axisFirstBinding || col != 0 || c.draft.Deadzone("split.yaw_left") != 4 {
		t.Fatal("split row did not adjust after leaving threshold editor")
	}
}
