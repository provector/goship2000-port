package setupui

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/controllers"
	"maps"
	"reflect"
	"strings"
	"time"
)

func (u *UI) openControllerEditor(screen string) {
	c := u.controllers
	if c.err != nil {
		u.message(c.err.Error())
		return
	}
	p, ok := c.session.Profiles[c.session.Selected]
	if !ok {
		u.message("Select a controller first. <None> keeps saved profiles.")
		return
	}
	clone := controllers.Clone(controllers.Config{Version: 1, Selected: p.ID, Profiles: map[string]controllers.Profile{p.ID: p}})
	q := clone.Profiles[p.ID]
	c.draft = &q
	c.draftThreshold = c.session.AxisButtonThreshold
	c.draftSwap = u.Doc.Config.Runtime.SwapYawRollAxis
	c.capture = nil
	c.wizard = false
	c.screen = screen
	c.returnRow, c.returnCol, c.returnOffset = 2, 0, 0
	u.restoreControllerTable()
}
func (u *UI) controllerTable(title string) *tview.Table {
	t := tview.NewTable().SetSelectable(true, false).SetSelectedStyle(tcell.StyleDefault.Foreground(yellow).Background(blue).Bold(true))
	t.SetBorder(true).SetTitle(strings.ToUpper(title)).SetBackgroundColor(red)
	u.App.EnableMouse(true)
	u.controllers.table = t
	u.body(t)
	u.App.SetFocus(t)
	return t
}
func cc(text string, selectable bool) *tview.TableCell {
	return tview.NewTableCell(tview.Escape(text)).SetSelectable(selectable).SetTextColor(yellow).SetBackgroundColor(red).SetAttributes(tcell.AttrBold)
}

// Keep both parts visible when a full combination exceeds its column.
func assignmentCell(text string, selectable bool) *tview.TableCell {
	c := cc(text, selectable)
	if strings.Contains(text, " + ") {
		c.SetReference(combinationLabel(text))
	}
	return c
}

func (u *UI) bindingText(id string) string {
	b, conflict := controllers.EffectiveBinding(*u.controllers.draft, id)
	if conflict {
		return "Legacy conflict: Enter resolves"
	}
	if b.Kind == "" {
		return "<Unassigned>"
	}
	return b.String()
}
func basicLabel(id string) string {
	switch id {
	case "menu.selector1":
		return "Selector #1"
	case "menu.selector2":
		return "Selector #2"
	case "weapon.weapon":
		return "Switch weapon"
	}
	return controllers.Label(id)
}

const (
	basicBack   = 2 // Two fixed header rows precede the selectable actions.
	basicWizard = basicBack + 1
	basicSwap   = 7
	basicSave   = 12
)

var basicRows = [...]int{4, 5, 6, 8, 9, 10, 11}

func basicIDAt(row int) (string, bool) {
	for i, r := range basicRows {
		if r == row {
			return controllers.Basic[i], true
		}
	}
	return "", false
}
func (u *UI) basicHelp(row, _ int) {
	if row == basicSwap {
		u.controllerHelp(u.Doc.Config.UI["swap_yaw_roll_axis"].Tooltip)
		return
	}
	if id, ok := basicIDAt(row); ok {
		a, _ := controllers.MappingAction(id)
		keys := "Enter: bind"
		if a.Axis {
			keys = "Enter: bind   Space: invert   Left/Right: deadzone"
		}
		if u.pad.hints {
			keys = "A: bind   Y: clear"
			if a.Axis {
				keys += "   X: invert   Left/Right: deadzone"
			}
		}
		help := basicLabel(id) + " | " + keys + "\n" + u.bindingText(id) + " | " + a.Keyboard
		if id == "flight.collective" {
			help += "\nA slider collective trims travel at its endpoints."
		}
		u.controllerHelp(help)
		return
	}
	switch row {
	case basicBack:
		u.controllerHelp("Return to the controller menu. SETUP asks before leaving with unsaved edits.")
	case basicWizard:
		u.controllerHelp("Assign seven controls in order. Esc skips a control and keeps its binding.")
	default:
		u.controllerHelp("Keep these bindings in SETUP. Choose Save & Exit on the main menu to use them in the game.")
	}
}
func (u *UI) basicTable() {
	u.helpPanel.buttonPreviewAxis = ""
	c := u.controllers
	t := u.controllerTable("Basic Controls - draft")
	for r := 0; r <= basicSave; r++ {
		for col := 0; col < 4; col++ {
			t.SetCell(r, col, cc("", false))
		}
	}
	namedColumns(t, []string{"Action", "Assignment", "Invert", "Deadzone"})
	t.SetCell(basicBack, 0, cc("<-- Back", true))
	t.SetCell(basicWizard, 0, cc("<Run Wizard>", true))
	for i, id := range controllers.Basic {
		row := basicRows[i]
		a, _ := controllers.MappingAction(id)
		b, _ := controllers.EffectiveBinding(*c.draft, id)
		t.SetCell(row, 0, cc(basicLabel(id), true))
		t.SetCell(row, 1, assignmentCell(u.bindingText(id), true))
		if a.Axis {
			u.showAxisLevel(t, row, 3, id)
			v := "Off"
			if b.Invert {
				v = "On"
			}
			t.SetCell(row, 2, cc(v, true))
		}
	}
	swapLabel := u.text("swap_yaw_roll_axis").Label
	if swapLabel == "Swap Yaw/Rotor and Roll/Bank" {
		swapLabel = "Swap Yaw and Roll"
	}
	t.SetCell(basicSwap, 0, cc(swapLabel, true))
	swapText := "Off"
	if c.draftSwap {
		swapText = "On"
	}
	t.SetCell(basicSwap, 1, cc(swapText, true))
	t.SetCell(basicSave, 0, cc("<Save>", true))
	t.SetFixed(2, 0)
	t.SetSelectionChangedFunc(u.basicHelp)
	t.SetSelectedFunc(func(row, col int) {
		if id, ok := basicIDAt(row); ok {
			c.returnRow, c.returnCol = row, 0
			c.returnOffset, _ = t.GetOffset()
			c.wizard = false
			u.beginCapture(id)
			return
		}
		switch row {
		case basicBack:
			u.requestControllerBack()
		case basicSwap:
			c.draftSwap = !c.draftSwap
			value := "Off"
			if c.draftSwap {
				value = "On"
			}
			t.GetCell(basicSwap, 1).SetText(value)
			u.basicHelp(basicSwap, col)
		case basicWizard:
			c.returnRow, c.returnCol = row, 0
			c.returnOffset, _ = t.GetOffset()
			c.wizard = true
			c.step = 0
			u.beginCapture(controllers.Basic[0])
		case basicSave:
			u.finishControllerEditor(true)
		}
	})
	t.Select(basicBack, 0)
}
func (u *UI) toggleBasicInvert(row int, id string) {
	c := u.controllers
	b, _ := controllers.EffectiveBinding(*c.draft, id)
	b.Invert = !b.Invert
	controllers.SetBinding(c.draft, id, b)
	value := "Off"
	if b.Invert {
		value = "On"
	}
	c.table.GetCell(row, 2).SetText(value)
	u.basicHelp(c.table.GetSelection())
}

func (u *UI) controllerActions() {
	c := u.controllers
	c.screen = "advanced"
	t := u.controllerTable("Advanced Controls - draft")
	namedColumns(t, []string{"Action", "Keyboard", "Assignment"})
	for col := 0; col < 3; col++ {
		t.SetCell(2, col, cc("", false))
	}
	t.SetCell(2, 0, cc("<-- Back", true))
	c.actionRows = map[int]controllers.Action{}
	actions := controllers.AdvancedActions()
	row := 3
	categories := []string{"Flight"}
	seen := map[string]bool{"Flight": true}
	for _, a := range actions {
		if a.Category != "Deferred" && !seen[a.Category] {
			categories = append(categories, a.Category)
			seen[a.Category] = true
		}
	}
	categories = append(categories, "Deferred")
	add := func(a controllers.Action) {
		c.actionRows[row] = a
		live := a.Status != "deferred"
		label := a.Label
		if !live {
			label += " (unavailable)"
		}
		value := u.bindingText(a.ID)
		if !live {
			value = "Unavailable"
		}
		t.SetCell(row, 0, cc(label, live))
		t.SetCell(row, 1, cc(a.Keyboard, false))
		t.SetCell(row, 2, assignmentCell(value, live))
		if !live {
			for col := 0; col < 3; col++ {
				t.GetCell(row, col).SetTextColor(tcell.ColorSilver)
			}
		}
		row++
	}
	for _, category := range categories {
		label := "------- " + category + " -------"
		for col := 0; col < 3; col++ {
			t.SetCell(row, col, cc("", false))
		}
		t.SetCell(row, 0, cc(label, false).SetReference(categoryHeader(label)))
		row++
		if category == "Flight" {
			for _, axis := range controllers.Basic[:4] {
				found := false
				for _, a := range actions {
					if a.ID == axis {
						add(a)
						found = true
						break
					}
				}
				if !found {
					a, _ := controllers.MappingAction(axis)
					for col := 0; col < 3; col++ {
						t.SetCell(row, col, cc("", false))
					}
					t.SetCell(row, 0, cc(a.Label+" (Basic)", false))
					t.SetCell(row, 1, cc("—", false))
					row++
				}
				for _, d := range controllers.AxisDirections {
					if d.Axis == axis {
						a, _ := controllers.MappingAction(d.ID)
						add(a)
					}
				}
			}
		}
		for _, a := range actions {
			if a.Category != category || category == "Flight" && a.Axis {
				continue
			}
			add(a)
		}
	}

	c.saveRow = row
	for col := 0; col < 3; col++ {
		t.SetCell(row, col, cc("", false))
	}
	t.SetCell(row, 0, cc("<Save>", true))
	t.SetFixed(2, 0)
	t.SetSelectionChangedFunc(func(row, col int) {
		u.helpPanel.buttonPreviewAxis = ""
		if a, ok := c.actionRows[row]; ok {
			if d, direction := controllers.DirectionByID(a.ID); direction {
				u.helpPanel.buttonPreviewAxis = d.Axis
			}
			u.controllerHelp(a.Label + "\nKeyboard: " + a.Keyboard + "\nAssignment: " + u.bindingText(a.ID))
		} else if row == c.saveRow {
			u.controllerHelp("Keep these bindings in SETUP. Choose Save & Exit on the main menu to use them in the game.")
		} else {
			u.controllerHelp("Return to the controller menu. SETUP asks before leaving with unsaved edits.")
		}
	})
	t.SetSelectedFunc(func(row, col int) {
		if row == 2 {
			u.requestControllerBack()
		} else if row == c.saveRow {
			u.finishControllerEditor(true)
		} else if a, ok := c.actionRows[row]; ok && a.Status != "deferred" {
			c.returnRow, c.returnCol = row, col
			c.returnOffset, _ = t.GetOffset()
			c.wizard = false
			u.beginCapture(a.ID)
		}
	})
	t.Select(2, 0)
}

// The session profile is untouched by edits. Each editor starts from its own
// deep clone, and Save is the only path that replaces the session profile.
func (u *UI) controllerDraftChanged() bool {
	c := u.controllers
	before := c.session.Profiles[c.draft.ID]
	after := *c.draft
	if c.draftSwap != u.Doc.Config.Runtime.SwapYawRollAxis ||
		(controllers.Config{AxisButtonThreshold: c.draftThreshold}).ButtonThreshold() != c.session.ButtonThreshold() {
		return true
	}
	for id := range before.Deadzones {
		if before.Deadzone(id) != after.Deadzone(id) {
			return true
		}
	}
	for id := range after.Deadzones {
		if before.Deadzone(id) != after.Deadzone(id) {
			return true
		}
	}
	// Alias consolidation on assignment is representational when the same
	// effective binding was selected. Preserve real legacy alias conflicts.
	for _, id := range []string{"menu.selector1", "menu.selector2"} {
		old, oldConflict := controllers.EffectiveBinding(before, id)
		now, newConflict := controllers.EffectiveBinding(after, id)
		if oldConflict != newConflict {
			return true
		}
		if !oldConflict && !reflect.DeepEqual(old, now) {
			return true
		}
	}
	sameBinding := func(a, b controllers.Binding) bool { return reflect.DeepEqual(a, b) }
	for id, binding := range before.Bindings {
		if !selectorAlias(before, id) && !sameBinding(binding, after.Bindings[id]) {
			return true
		}
	}
	for id, binding := range after.Bindings {
		if !selectorAlias(after, id) && !sameBinding(binding, before.Bindings[id]) {
			return true
		}
	}
	return !maps.EqualFunc(before.AxisButtons, after.AxisButtons, sameBinding)
}

func selectorAlias(p controllers.Profile, id string) bool {
	logical := controllers.LogicalID(id)
	if logical != "menu.selector1" && logical != "menu.selector2" {
		return false
	}
	_, conflict := controllers.EffectiveBinding(p, logical)
	return !conflict
}

func (u *UI) controllerModal(m *tview.Modal, height int) {
	u.controllers.exitModal = m
	m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
	u.controllerOverlay(m, 62, height)
}

func unsavedChangesModal() *tview.Modal {
	m := tview.NewModal().SetText("Would you like to save your changes before leaving?").
		AddButtons([]string{"Save", "Discard", "Cancel"}).SetFocus(2)
	m.SetBorder(true).SetTitle("Unsaved changes")
	return m
}

func (u *UI) requestControllerBack() {
	if !u.controllerDraftChanged() {
		u.finishControllerEditor(false)
		return
	}
	m := unsavedChangesModal()
	m.SetDoneFunc(func(i int, _ string) {
		u.closeControllerPopup()
		switch i {
		case 0:
			u.finishControllerEditor(true)
		case 1:
			u.finishControllerEditor(false)
		}
	})
	u.controllerModal(m, 8)
}

func (u *UI) finishControllerEditor(save bool) {
	c := u.controllers
	parent := map[string]string{"basic": "basic_controls", "advanced": "advanced_controls", "axis": "advanced_axis"}[c.screen]
	if save {
		next := c.session
		next.Profiles = maps.Clone(next.Profiles)
		next.Profiles[c.draft.ID] = *c.draft
		next.AxisButtonThreshold = c.draftThreshold
		next.Version = controllers.RequiresVersion(next)
		if err := next.Validate(); err != nil {
			m := tview.NewModal().SetText(tview.Escape(err.Error())).AddButtons([]string{"OK"})
			m.SetDoneFunc(func(int, string) { u.closeControllerPopup() })
			u.controllerModal(m, 10)
			return
		}
		c.session = next
		u.Doc.Config.Runtime.SwapYawRollAxis = c.draftSwap
	}
	c.draft = nil
	c.screen = ""
	c.capture = nil
	c.rearm = nil
	c.wizard = false
	u.open("controls")
	for row, setting := range u.settings {
		if setting.ID == parent {
			u.Table.Select(row, 0)
			break
		}
	}
}
func (u *UI) restoreControllerTable() {
	c := u.controllers
	if c.screen == "basic" {
		u.basicTable()
	} else if c.screen == "axis" {
		u.advancedAxisTable()
	} else {
		u.controllerActions()
	}
	c.table.SetOffset(c.returnOffset, 0)
	c.table.Select(c.returnRow, c.returnCol)
}
func (u *UI) controllerOverlay(p tview.Primitive, width, height int) {
	u.resetNavigationRepeat()
	u.popup = true
	u.refreshFooter()
	panel := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(p, width, 0, true).AddItem(nil, 0, 1, false)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 0, false).AddItem(panel, height, 0, true)
	layout.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		_, _, _, blueHeight := u.helpPanel.GetRect()
		layout.ResizeItem(nil, min(blueHeight, max(0, h-height-1)), 0)
		return x, y, w, h
	})
	u.Pages.AddPage("popup", layout, true, true)
	u.App.SetFocus(p)
}
func (u *UI) closeControllerPopup() {
	u.controllers.levelForm = nil
	u.controllers.exitModal = nil
	u.closePopup()
	if u.controllers.screen != "" {
		t := u.controllers.table
		u.App.SetFocus(t)
		t.Select(t.GetSelection())
	}
}
func (u *UI) beginCapture(id string) {
	c := u.controllers
	c.captureID = controllers.LogicalID(id)
	if _, conflict := controllers.EffectiveBinding(*c.draft, id); conflict {
		u.resolveLegacyCapture(id)
		return
	}
	u.startCapture(c.captureID)
}
func (u *UI) startCapture(id string) {
	c := u.controllers
	if !c.connected {
		u.controllerHelp("Reconnect the controller or select another device. Your bindings are saved.")
		return
	}
	c.captureID = id
	c.deadline = time.Now().Add(captureTimeout)
	c.seconds = 10
	c.capture = controllers.NewCapture(id, c.snapshot.States[c.device.Instance])
	c.capture.GuardHeldAxes(*c.draft, u.helpPanel.threshold(), c.attachedAxes)
	v := newCapturePanel(u)
	c.captureView = v
	v.SetText(tview.Escape(u.captureText()))
	u.controllerOverlay(v, 68, 12)
	if u.pad.hints {
		u.controllerHelp("Release held controls first. Hold one and press another for a combination. Waiting cancels an idle assignment.")
	} else {
		u.controllerHelp("Release held controls first. For a combination, hold one and press another. Space clears the binding. Esc keeps the old binding.")
	}
}
func (u *UI) captureText() string {
	c := u.controllers
	step := ""
	if c.wizard {
		step = fmt.Sprintf("Wizard %d / %d\n", c.step+1, len(controllers.Basic))
	}
	prompt := "Return the used axis to its starting position / release controls to re-arm"
	if c.capture != nil {
		prompt = c.capture.Prompt
	}
	return step + controllers.Label(c.captureID) + "\n" + prompt + "\n\nEsc: " + map[bool]string{true: "skip row (keep old)", false: "cancel (keep old)"}[c.wizard] + "   Space: clear binding"
}
func (u *UI) acceptCaptured(b controllers.Binding) {
	c := u.controllers
	old := c.capture
	c.capture = nil
	prior, _ := controllers.EffectiveBinding(*c.draft, c.captureID)
	if b.Kind == "axis" || b.Kind == "pair" {
		b.Invert = prior.Invert
	}
	conflicts := controllers.Conflicts(*c.draft, c.captureID, b)
	apply := func() {
		for _, key := range conflicts {
			old := c.draft.Bindings[key]
			controllers.SetBinding(c.draft, key, controllers.Binding{Invert: old.Kind == "axis" && old.Invert})
		}
		controllers.SetBinding(c.draft, c.captureID, b)
		u.afterCapture(old)
	}
	if len(conflicts) == 0 {
		apply()
		return
	}
	c.pending = &b
	labels := make([]string, len(conflicts))
	for i, id := range conflicts {
		labels[i] = basicLabel(id)
	}
	// Digital ownership conflicts require a manual clear in the owning row.
	if b.Control != nil && !isSplitAssignment(c.captureID) {
		text := ""
		names := strings.Join(labels, ", ")
		if len(labels) > 2 {
			names = fmt.Sprintf("%s, %s and %d more", labels[0], labels[1], len(labels)-2)
		}
		for _, id := range conflicts {
			owner, _ := controllers.EffectiveBinding(*c.draft, id)
			if owner.Control == nil || isSplitAssignment(id) {
				continue
			}
			switch {
			case b.Control.Modifier != nil && owner.Control.Modifier == nil:
				text = fmt.Sprintf("%s is already assigned to %s and cannot be used as a modifier.", b.Control.Modifier.String(), names)
			case b.Control.Modifier == nil && owner.Control.Modifier != nil:
				text = fmt.Sprintf("%s is already used as a modifier for %s.", b.String(), names)
			default:
				text = fmt.Sprintf("%s is already assigned to %s.", b.String(), names)
			}
			break
		}
		if text == "" && b.Control.Modifier != nil {
			text = fmt.Sprintf("%s conflicts with %s.", b.String(), names)
		}
		if text != "" {
			if c.wizard {
				c.rearm = old
			}
			m := tview.NewModal().SetText(tview.Escape(text + " Clear the conflicting assignments first.")).AddButtons([]string{"OK"}).SetDoneFunc(func(_ int, _ string) { u.afterCapture(old) })
			m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
			u.controllerOverlay(m, 70, 12)
			return
		}
	}
	m := tview.NewModal().SetText("Control also used here: " + strings.Join(labels, ", ") + ". Move it to this action?").AddButtons([]string{"Move binding", "Cancel"}).SetDoneFunc(func(i int, _ string) {
		c.pending = nil
		if i == 0 {
			apply()
		} else {
			u.afterCapture(nil)
		}
	})
	m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
	u.controllerOverlay(m, 70, 8)
}
func isSplitAssignment(id string) bool {
	for _, d := range controllers.SplitAxes {
		if d.ID == id {
			return true
		}
	}
	return false
}
func (u *UI) afterCapture(used *controllers.Capture) {
	c := u.controllers
	u.closeControllerPopup()
	c.capture = nil
	c.rearm = nil
	c.pending = nil
	if c.wizard {
		c.step++
		if c.step < len(controllers.Basic) {
			c.captureID = controllers.Basic[c.step]
			if used != nil && used.Binding.Control != nil && used.Binding.Control.Modifier != nil {
				c.rearm = used
				c.captureView = newCapturePanel(u)
				c.captureView.SetText(u.captureText())
				u.controllerOverlay(c.captureView, 68, 12)
				return
			}
			u.beginCapture(c.captureID)
			if used != nil && used.Binding.Kind == "axis" && c.capture != nil && used.Binding.Axis < len(used.Baseline.Axes) {
				c.capture.SuppressAxis(used.Binding.Axis, used.Baseline.Axes[used.Binding.Axis])
			} else if used != nil && c.capture != nil && used.Binding.Control != nil && used.Binding.Control.Kind == "axis_travel" {
				v := used.Binding.Control
				c.capture.SuppressAxis(v.Index, v.Rest)
			}
			return
		}
		c.wizard = false
	}
	u.restoreControllerTable()
}
func (u *UI) controllerInput(e *tcell.EventKey) (*tcell.EventKey, bool) {
	c := u.controllers
	if c == nil {
		return e, false
	}
	if !c.wizard && !c.swallowTransition {
		c.keyUntil = time.Time{}
	}
	if e.Key() != c.lastKey || e.Rune() != c.lastRune {
		c.keyUntil = time.Time{}
		c.swallowTransition = false
	} else if time.Now().Before(c.keyUntil) {
		c.keyUntil = time.Now().Add(750 * time.Millisecond)
		return nil, true
	}
	if (c.capture != nil || c.rearm != nil) && c.pending == nil {
		escape := e.Key() == tcell.KeyEscape
		clear := e.Key() == tcell.KeyRune && e.Rune() == ' '
		if escape || clear {
			now := time.Now()

			c.swallowTransition = clear || c.wizard
			c.lastKey, c.lastRune = e.Key(), e.Rune()
			c.keyUntil = now.Add(750 * time.Millisecond)
			if clear {
				controllers.SetBinding(c.draft, c.captureID, controllers.Binding{})
			}
			c.capture = nil
			c.rearm = nil
			if c.wizard {
				u.afterCapture(nil)
			} else {
				u.closeControllerPopup()
				u.restoreControllerTable()
			}
		}
		return nil, true
	}
	if c.screen != "" && u.popup && c.pending == nil && (e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyBackspace2) {
		if _, editing := u.App.GetFocus().(*tview.InputField); editing && e.Key() != tcell.KeyEscape {
			return e, true
		}
		u.closeControllerPopup()
		return nil, true
	}
	if c.pending != nil && (e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyBackspace2) {
		c.pending = nil
		u.afterCapture(c.rearm)
		return nil, true
	}

	if !u.popup && (c.screen == "basic" || c.screen == "axis") {
		row, _ := c.table.GetSelection()
		switch e.Key() {
		case tcell.KeyUp:
			u.moveAxisRow(-1)
			return nil, true
		case tcell.KeyDown:
			u.moveAxisRow(1)
			return nil, true
		}
		if id, ok := u.levelID(row); ok {
			v, lo, hi := u.axisLevel(id)
			if next, handled := adjustLevel(e.Key(), v, lo, hi); handled {
				u.setAxisLevel(row, c.table.GetColumnCount()-1, id, next)
				return nil, true
			}
		}
		if e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyRight || e.Key() == tcell.KeyTab || e.Key() == tcell.KeyBacktab {
			return nil, true
		}
		// tview also treats these runes as horizontal scrolling shortcuts.
		if e.Key() == tcell.KeyRune && (e.Rune() == 'h' || e.Rune() == 'l') {
			return nil, true
		}
		if c.screen == "basic" && e.Key() == tcell.KeyRune && e.Rune() == ' ' {
			if id, ok := basicIDAt(row); ok && isAxis(id) {
				u.toggleBasicInvert(row, id)
			}
			return nil, true
		}
	}
	if c.screen != "" && !u.popup && (e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyBackspace2) {
		u.requestControllerBack()
		return nil, true
	}
	return e, false
}

func (u *UI) resolveLegacyCapture(id string) {
	c := u.controllers
	ids := controllers.BindingIDs(id)
	c.capture = nil
	c.pending = &controllers.Binding{}
	m := tview.NewModal().SetText("Choose a binding for both uses. Cancel keeps both.\nMenu: " + c.draft.Bindings[ids[0]].String() + "\nFlight: " + c.draft.Bindings[ids[1]].String()).AddButtons([]string{"Use menu", "Use flight", "Bind new", "Cancel"})
	m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
	m.SetDoneFunc(func(i int, _ string) {
		c.pending = nil
		u.closeControllerPopup()
		if i == 0 || i == 1 {
			u.acceptCaptured(c.draft.Bindings[ids[i]])
		} else if i == 2 {
			u.startCapture(controllers.LogicalID(id))
		} else {
			u.afterCapture(nil)
		}
	})
	u.controllerOverlay(m, 70, 10)
	u.controllerHelp("Menu and flight use different bindings. Choose which to keep or assign a new one. Esc keeps both.")
}

func collectiveSource(p *controllers.Profile) string {
	if p.CollectiveSource == "slider" {
		return "slider"
	}
	return "centered"
}
func collectiveSourceLabel(p *controllers.Profile) string {
	if collectiveSource(p) == "slider" {
		return "Slider"
	}
	return "Centered stick"
}
func collectiveModeLabel(mode string) string {
	switch mode {
	case "relative":
		return "Relative"
	case "relative_height":
		return "Relative Height"
	}
	return "Absolute"
}

func collectiveHelp(mode string) string {
	switch mode {
	case "relative":
		return "Relative: move the stick away from center to change thrust. With a slider, move it to change thrust and stop to hold."
	case "relative_height":
		return "Relative Height: center the control to hold height on Easy. Realistic or a critical failure uses manual relative thrust."
	default:
		return "Absolute: lever position sets thrust. Move through the current setting to take control after launch, Resume or keyboard use."
	}
}
