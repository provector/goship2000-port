package setupui

import (
	"os"
	"reflect"
	"testing"

	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/controllers"
)

func TestControllerEditorLeaveRoutes(t *testing.T) {
	for _, editor := range []string{"basic", "advanced", "axis"} {
		for _, route := range []string{"Escape", "Backspace", "Back row", "B", "A on Back row"} {
			t.Run(editor+"/"+route, func(t *testing.T) {
				d := newPadDriver(t)
				u, c := d.u, d.u.controllers
				leave := func() {
					switch route {
					case "Escape":
						u.widgetKey(tcell.KeyEscape)
					case "Backspace":
						u.widgetKey(tcell.KeyBackspace2)
					case "Back row":
						c.table.Select(2, 0)
						u.widgetKey(tcell.KeyEnter)
					case "B":
						d.tap(padB)
					case "A on Back row":
						c.table.Select(2, 0)
						d.tap(padA)
					}
				}
				u.openControllerEditor(editor)
				leave()
				if c.draft != nil || u.popup || u.menu != "controls" {
					t.Fatal("unchanged Back did not leave")
				}
				u.openControllerEditor(editor)
				c.draftSwap = !c.draftSwap
				leave()
				if c.exitModal == nil || !u.popup {
					t.Fatal("dirty Back lacked confirmation")
				}
				row, col := c.table.GetSelection()
				offset, _ := c.table.GetOffset()
				d.tap(padA)
				if u.popup || !u.controllerDraftChanged() {
					t.Fatal("initial choice did not cancel")
				}
				r, k := c.table.GetSelection()
				o, _ := c.table.GetOffset()
				if r != row || k != col || o != offset {
					t.Fatal("Cancel moved editor selection")
				}
				leave()
				d.tap(padB)
				if u.popup || c.draft == nil {
					t.Fatal("B propagated beyond modal")
				}
				leave()
				u.widgetKey(tcell.KeyLeft)
				u.widgetKey(tcell.KeyEnter)
				if c.draft != nil || u.popup || u.Doc.Config.Runtime.SwapYawRollAxis {
					t.Fatal("Discard published draft or stayed")
				}
			})
		}
	}
}

func TestControllerEditorEffectiveChangeAndSaveTransaction(t *testing.T) {
	u := controllerUIForController(t)
	c := u.controllers
	u.openControllerEditor("axis")
	c.draft.Deadzones = map[string]int{"split.yaw_left": 5}
	c.draftThreshold = 50
	if u.controllerDraftChanged() {
		t.Fatal("expanded defaults")
	}
	c.draft.Deadzones["split.yaw_left"] = 6
	if !u.controllerDraftChanged() {
		t.Fatal("missing deadzone change")
	}
	c.draft.Deadzones["split.yaw_left"] = 5
	c.draftThreshold = 51
	if !u.controllerDraftChanged() {
		t.Fatal("missing threshold change")
	}
	c.draftThreshold = 50
	u.widgetKey(tcell.KeyEscape)
	if u.popup || c.draft != nil {
		t.Fatal("returning to effective defaults did not clear the change")
	}
	u.openControllerEditor("basic")
	p := c.session.Profiles[c.session.Selected]
	controls := []controllers.Control{
		{Kind: "button", Index: 3},
		{Kind: "button", Index: 3, Modifier: &controllers.Control{Kind: "button", Index: 4}},
		{Kind: "button", Index: 3, Modifier: &controllers.Control{Kind: "key_modifier", Index: 0}},
		{Kind: "axis_travel", Index: 3, Sign: -1},
		{Kind: "axis_travel", Index: 3, Sign: 1},
	}
	for i := range controls {
		controllers.SetBinding(c.draft, "menu.selector1", controllers.Binding{Kind: "control", Control: &controls[i]})
		if !u.controllerDraftChanged() {
			t.Fatal("unobserved binding", controls[i])
		}
		controllers.SetBinding(c.draft, "menu.selector1", controllers.Binding{})
		if u.controllerDraftChanged() {
			t.Fatal("clear did not restore original")
		}
	}
	c.draft.Bindings["flight.roll"] = controllers.Binding{Kind: "axis", Axis: 1, Invert: true}
	if !u.controllerDraftChanged() {
		t.Fatal("unobserved inversion")
	}
	c.draft.Bindings["flight.roll"] = controllers.Binding{Kind: "axis", Axis: 255}
	u.widgetKey(tcell.KeyEscape)
	u.widgetKey(tcell.KeyRight)
	u.widgetKey(tcell.KeyEnter)
	if c.exitModal == nil || c.draft.Bindings["flight.roll"].Axis != 255 || !reflect.DeepEqual(c.session.Profiles[p.ID], p) {
		t.Fatal("invalid Save lost draft or changed session")
	}
	u.widgetKey(tcell.KeyEscape)
	delete(c.draft.Bindings, "flight.roll")
	controllers.SetBinding(c.draft, "menu.selector1", controllers.Binding{Kind: "control", Control: &controls[2]})
	before, _ := os.ReadFile(c.doc.Path)
	u.widgetKey(tcell.KeyEscape)
	u.widgetKey(tcell.KeyRight)
	u.widgetKey(tcell.KeyEnter)
	after, _ := os.ReadFile(c.doc.Path)
	if c.draft != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("editor Save failed or wrote disk")
	}
	u.openControllerEditor("advanced")
	if u.controllerDraftChanged() {
		t.Fatal("fresh baseline")
	}
	c.draft.Bindings["menu.selector1"].Control.Modifier.Index = 1
	if !u.controllerDraftChanged() || c.session.Profiles[p.ID].Bindings["menu.selector1"].Control.Modifier.Index != 0 {
		t.Fatal("nested pointer aliased the baseline")
	}
	u.widgetKey(tcell.KeyEscape)
	u.widgetKey(tcell.KeyLeft)
	u.widgetKey(tcell.KeyEnter)
	if c.draft != nil {
		t.Fatal("discard stayed in editor")
	}
	if err := u.saveSession(); err != nil {
		t.Fatal(err)
	}
	doc, err := controllers.Load(c.doc.Path)
	if err != nil || !reflect.DeepEqual(doc.Config.Profiles[p.ID].Bindings["menu.selector1"].Control, &controls[2]) {
		t.Fatal("final Save discarded accepted edit from another editor", err)
	}
}

func TestRestoringDisplayedDeadzoneRetainsLegacyTransfer(t *testing.T) {
	u := controllerUIForController(t)
	c := u.controllers
	p := c.session.Profiles[c.session.Selected]
	p.Bindings["flight.pitch"] = controllers.Binding{Kind: "axis", Axis: 0}
	c.session.Profiles[p.ID] = p
	u.openControllerEditor("basic")
	original := c.draft.Deadzone("flight.pitch")
	c.table.Select(4, 0)
	u.widgetKey(tcell.KeyRight)
	if !u.controllerDraftChanged() {
		t.Fatal("slider did not change")
	}
	u.widgetKey(tcell.KeyLeft)
	if c.draft.Deadzone("flight.pitch") != original || len(c.draft.Deadzones) != 0 || u.controllerDraftChanged() {
		t.Fatal("restoring the slider installed a new explicit transfer curve")
	}
	u.widgetKey(tcell.KeyEscape)
	if c.draft != nil || u.popup {
		t.Fatal("restored slider prompted on exit")
	}
}

func TestControllerCaptureAndConflictLeaveUnchanged(t *testing.T) {
	d := newPadDriver(t)
	u, c := d.u, d.u.controllers
	p := c.session.Profiles[c.session.Selected]
	p.Bindings["menu.selector1"] = controllers.Binding{Kind: "control", Control: &controllers.Control{Kind: "button", Index: 6}}
	c.session.Profiles[p.ID] = p
	u.openControllerEditor("basic")
	d.arm(10)
	u.widgetKey(tcell.KeyEscape)
	if c.draft == nil || u.popup || u.controllerDraftChanged() {
		t.Fatal("capture cancellation changed editor")
	}
	d.arm(10)
	d.tap(5)
	if !u.popup {
		t.Fatal("duplicate did not show conflict")
	}
	d.tap(padA)
	if u.popup || u.controllerDraftChanged() {
		t.Fatal("rejection changed editor")
	}
	d.tap(padB)
	if u.popup || c.draft != nil {
		t.Fatal("unchanged editor did not leave")
	}
}
