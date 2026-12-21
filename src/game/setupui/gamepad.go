package setupui

import (
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/internal/setupwindow"
)

// These are SDL_GameControllerButton values, independent of raw button indices.
const (
	padA = iota
	padB
	padX
	padY
	_
	_
	padStart
	padL3
	padR3
	padLB
	padRB
	padUp
	padDown
	padLeft
	padRight
)
const captureTimeout = 10 * time.Second

type setupNavigation struct {
	instance                         int32
	releaseDevice                    int32
	release                          []controllers.Control
	connected, hints, drain, opening bool
	held, stick                      uint32
	repeatAt                         time.Time
	vertical                         verticalRepeat
}

func (n *setupNavigation) owner(pads []setupwindow.Gamepad, preferred int32) (setupwindow.Gamepad, bool) {
	for _, p := range pads {
		if n.connected && p.Instance == n.instance {
			return p, true
		}
	}
	for _, p := range pads {
		if p.Instance == preferred {
			return p, true
		}
	}
	for _, p := range pads {
		if p.Player == 0 {
			return p, true
		}
	}
	if len(pads) > 0 {
		return pads[0], true
	}
	return setupwindow.Gamepad{}, false
}

// Engage the dominant stick direction beyond 65%, release below 40%.
// The D-pad takes precedence; triggers and the right stick have no menu role.
func (n *setupNavigation) buttons(p setupwindow.Gamepad) uint32 {
	x, y := int(p.X), int(p.Y)
	distances := [4]int{-y, y, -x, x}
	best := 0
	for i, d := range distances {
		if d > distances[best] {
			best = i
		}
	}
	dir := uint32(1) << (padUp + best)
	if distances[best] >= 21300 || n.stick == dir && distances[best] >= 13100 {
		n.stick = dir
	} else {
		n.stick = 0
	}
	if p.Buttons&(15<<padUp) != 0 {
		return p.Buttons
	}
	return p.Buttons | n.stick
}

func (u *UI) capturing() bool {
	c := u.controllers
	return c.capture != nil || c.rearm != nil && c.pending == nil
}

// Sample on the widget owner. Capture always sees the configured device's
// raw input before mapped navigation can dispatch an action from this poll.
func (u *UI) sampleNavigation(s controllers.Snapshot, changed bool, pads []setupwindow.Gamepad, now time.Time, scale func(int)) {
	c, n := u.controllers, &u.pad
	owned := u.capturing()
	if n.connected && owned && !slices.ContainsFunc(pads, func(p setupwindow.Gamepad) bool { return p.Instance == n.instance }) {
		u.cancelIdleCapture()
	}
	previous := c.capture
	if changed {
		u.applyControllerSnapshot(s)
	}
	preferred := int32(-1)
	if c.connected {
		preferred = c.device.Instance
	}
	p, found := n.owner(pads, preferred)
	newDevice := found && (!n.connected || p.Instance != n.instance)

	if !found || newDevice {
		n.stick = 0
		n.drain = true
		n.opening = false
	}
	if !found {
		u.padHints(false)
	}
	n.connected, n.instance = found, p.Instance
	held := n.buttons(p)
	fresh := held &^ n.held
	last := n.held
	n.held = held
	if n.opening && held&(1<<padA) == 0 {
		n.opening = false
		if cap := c.capture; cap != nil {
			c.capture = controllers.NewCapture(c.captureID, c.snapshot.States[c.device.Instance])
			c.capture.GuardHeldAxes(*c.draft, u.helpPanel.threshold(), c.attachedAxes)
		}
	}
	if previous != nil && previous.Done {
		n.releaseDevice = c.device.Instance
		n.release = previous.Binding.Uses()
	}
	if !c.connected || n.releaseDevice != c.device.Instance {
		n.release = nil
	}
	if len(n.release) > 0 {
		raw := s.States[n.releaseDevice]
		n.release = slices.DeleteFunc(n.release, func(v controllers.Control) bool {
			if v.Modifier != nil && v.Modifier.Active(raw, c.session.ButtonThreshold(), true) {
				return false
			}
			v.Modifier = nil
			return !v.Active(raw, c.session.ButtonThreshold(), true)
		})
	}
	if cap := c.capture; cap != nil && cap.InProgress() {
		c.deadline = now.Add(captureTimeout)
	}
	if cap := c.capture; cap != nil && !cap.InProgress() {
		left := c.deadline.Sub(now)
		c.seconds = min(10, max(0, int((left+time.Second-1)/time.Second)))
		if left <= 0 {
			u.cancelIdleCapture()
		}
	}
	if owned || u.capturing() || u.busy || len(n.release) > 0 {
		n.drain = true
	}
	if n.drain {
		n.vertical = verticalRepeat{}
		n.drain = held != 0
		return
	}
	if !found || held == 0 {
		n.vertical = verticalRepeat{}
		return
	}
	vertical := held == 1<<padUp || held == 1<<padDown
	accelerate := vertical && u.verticalNavigationAllowed()
	if held != last {
		n.vertical = verticalRepeat{}
	}
	if fresh != 0 {
		if vertical {
			n.vertical.begin(now)
		}
		n.repeatAt = now.Add(initialRepeatDelay)
	} else if held == last && held&(held-1) == 0 {
		if accelerate {
			if n.vertical.step(now) {
				fresh = held
			}
		} else if held&(15<<padUp) != 0 && !now.Before(n.repeatAt) {
			fresh = held
			n.repeatAt = now.Add(110 * time.Millisecond)
		}
	}
	// Do not dispatch either command while both vertical directions are held.
	if held&(3<<padUp) == 3<<padUp {
		return
	}
	// Ambiguous simultaneous commands require a new deliberate press.
	if fresh == 0 || fresh&(fresh-1) != 0 {
		return
	}
	u.arrows.repeat = verticalRepeat{}
	u.padHints(true)
	button := bits.TrailingZeros32(fresh)
	oldFocus := u.App.GetFocus()
	u.padCommand(button, scale)
	if u.capturing() {
		n.opening = button == padA
		n.drain = true
	}
	if u.App.GetFocus() != oldFocus {
		n.drain = true
	}
}

func (u *UI) cancelIdleCapture() {
	c := u.controllers
	c.capture = nil
	c.rearm = nil
	c.pending = nil
	c.wizard = false
	u.pad.opening = false
	u.closeControllerPopup()
	u.restoreControllerTable()
}

func (u *UI) widgetKey(key tcell.Key) {
	e := u.handleKey(tcell.NewEventKey(key, 0, 0))
	if e != nil {
		u.Pages.InputHandler()(e, func(p tview.Primitive) { u.App.SetFocus(p) })
	}
}

func (u *UI) padCommand(b int, scale func(int)) {
	c := u.controllers
	switch b {
	case padA:
		u.widgetKey(tcell.KeyEnter)
	case padB:
		u.widgetKey(tcell.KeyEscape)
	case padL3, padR3:
		if !u.popup && !u.busy {
			if b == padL3 {
				scale(-1)
			} else {
				scale(1)
			}
		}
	case padStart:
		if !u.popup {
			u.confirmPadSave()
		}
	case padX, padY:
		if u.playlist != nil && !u.popup && b == padX {
			u.togglePreview()
			return
		}
		if u.popup || c.draft == nil {
			return
		}
		row, _ := c.table.GetSelection()
		var id string
		switch c.screen {
		case "basic":
			id, _ = basicIDAt(row)
		case "axis":
			if row >= axisFirstBinding && row < axisSave {
				id = controllers.SplitAxes[row-axisFirstBinding].ID
			}
		case "advanced":
			if a, ok := c.actionRows[row]; ok && a.Status != "deferred" {
				id = a.ID
			}
		}
		if id == "" {
			return
		}
		if b == padX {
			if c.screen == "basic" && isAxis(id) {
				u.toggleBasicInvert(row, id)
			}
			return
		}
		controllers.SetBinding(c.draft, id, controllers.Binding{})
		c.returnRow, c.returnCol = row, 0
		c.returnOffset, _ = c.table.GetOffset()
		u.restoreControllerTable()
	case padLB, padRB:
		d := 1
		if b == padLB {
			d = -1
		}
		if u.popup && u.choicePicker != nil {
			for range u.choicePicker.GetItemCount() {
				u.padRow(d)
			}
		} else if t, ok := u.App.GetFocus().(*tview.Table); ok {
			_, _, _, h := t.GetInnerRect()
			for i := 0; i < max(1, h-2); i++ {
				u.padRow(d)
			}
		} else if b == padLB {
			u.widgetKey(tcell.KeyPgUp)
		} else {
			u.widgetKey(tcell.KeyPgDn)
		}
	case padUp, padDown:
		if u.popup {
			switch u.App.GetFocus().(type) {
			case *tview.InputField, *tview.Button:
				if b == padUp {
					u.widgetKey(tcell.KeyBacktab)
				} else {
					u.widgetKey(tcell.KeyTab)
				}
				return
			}
		}
		if b == padUp {
			u.padRow(-1)
		} else {
			u.padRow(1)
		}
	case padLeft, padRight:
		d := 1
		key := tcell.KeyRight
		if b == padLeft {
			d = -1
			key = tcell.KeyLeft
		}
		if !u.popup {
			if u.playlist != nil {
				u.widgetKey(key)
				return
			}
			if c.screen != "" {
				row, _ := c.table.GetSelection()
				if _, ok := u.levelID(row); ok {
					u.widgetKey(key)
				}
				return
			}
			if u.menu == "" {
				return
			}
			row, _ := u.Table.GetSelection()
			s := u.settings[row]
			switch s.Kind {
			case "level":
				u.widgetKey(key)
				return
			case "toggle":
				value := s.Get(&u.Doc.Config)
				on := strings.EqualFold(value, "on") || strings.EqualFold(value, "true")
				if on != (d > 0) {
					u.activate(row)
				}
				return
			case "distance":
				u.adjustDistance(row, d)
				return
			case "cycle":
				i := slices.Index(s.Choices, s.Get(&u.Doc.Config))
				u.change(row, s.Choices[(i+d+len(s.Choices))%len(s.Choices)])
				return
			case "choice":
				// Select via the existing picker so media checks and preset
				// confirmations have the same ownership as keyboard edits.
				u.activate(row)
				if l, ok := u.App.GetFocus().(*tview.List); ok {
					start := l.GetCurrentItem()
					for offset := 1; offset < len(s.Choices); offset++ {
						i := (start + offset*d + len(s.Choices)) % len(s.Choices)
						if s.Choices[i] == "amiga" && u.amiga.unavailable(s.ID) != "" {
							continue
						}
						l.SetCurrentItem(i)
						u.widgetKey(tcell.KeyEnter)
						return
					}
					u.closePopup()
				}
				return
			}
			return // No horizontal operation on a heading, action or text-only row.
		}
		if _, ok := u.App.GetFocus().(*tview.List); ok {
			u.padRow(d)
			return
		}
		if field, ok := u.App.GetFocus().(*tview.InputField); ok && u.numericField() {
			if v, err := strconv.Atoi(field.GetText()); err == nil {
				next := v + d
				if c.levelForm != nil {
					row, _ := c.table.GetSelection()
					id, _ := u.levelID(row)
					_, lo, hi := u.axisLevel(id)
					next = max(lo, min(hi, next))
				} else if row, _ := u.Table.GetSelection(); u.settings[row].Kind == "level" {
					lo := 0
					if u.settings[row].ID == "controller_pointer_speed" {
						lo = -100
					}
					if u.settings[row].ID == "gps_divisor" {
						next = max(1, min(16, next))
					} else {
						next = max(lo, min(100, next))
					}
				}
				field.SetText(strconv.Itoa(next))
			}
			return
		}
		u.widgetKey(key)
	}
}

func (u *UI) numericField() bool {
	if u.controllers.levelForm != nil {
		return true
	}
	if u.menu == "" || u.controllers.screen != "" {
		return false
	}
	r, _ := u.Table.GetSelection()
	s := u.settings[r]
	if s.Kind == "level" {
		return true
	}
	// Text fields can contain numeric paths or filenames; keep those as text.
	switch s.ID {
	case "log_limit", "fade", "gps_divisor", "repeat_delay", "repeat_interval", "queue", "recording", "tick_rate", "preview_rate", "dev_seed", "arrangement", "cockpit_aircraft", "pointer_x", "pointer_y":
		return true
	}
	return false
}

func (u *UI) padRow(d int) {
	if u.popup && u.choicePicker != nil {
		row, _ := u.Table.GetSelection()
		s := u.settings[row]
		for i := u.choicePicker.GetCurrentItem() + d; i >= 0 && i < len(s.Choices); i += d {
			if s.Choices[i] != "amiga" || u.amiga.unavailable(s.ID) == "" {
				u.choicePicker.SetCurrentItem(i)
				break
			}
		}
		return
	}
	key := tcell.KeyDown
	if d < 0 {
		key = tcell.KeyUp
	}
	if !u.popup && u.controllers.screen == "" && u.menu != "" {
		row, _ := u.Table.GetSelection()
		for i := row + d; i >= 0 && i < len(u.settings); i += d {
			if s := u.settings[i]; s.Kind != "disabled" && (s.ID != "amiga_squad_formation_ambience" || u.amiga.unavailable(s.ID) == "") {
				u.Table.Select(i, 0)
				break
			}
		}
		return
	}
	u.widgetKey(key)
}

func (u *UI) confirmPadSave() {
	if u.playlist != nil {
		u.confirmPlaylistSave()
		return
	}
	editor := u.controllers.draft != nil
	label := "Save & Exit"
	text := "Save SETUP settings and exit?"
	if editor {
		label = "Save draft"
		text = "Keep these controller edits in this SETUP session?"
	}
	m := tview.NewModal().SetText(text).AddButtons([]string{"Cancel", label})
	m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
	m.SetDoneFunc(func(i int, _ string) {
		if editor {
			u.closeControllerPopup()
			if i == 1 {
				u.finishControllerEditor(true)
			}
		} else {
			u.closePopup()
			if i == 1 {
				u.saveAndExit(false)
			}
		}
	})
	if editor {
		u.controllerOverlay(m, 62, 8)
	} else {
		u.overlay(m, 62, 8)
	}
}

func (u *UI) keyboardActivity() {
	u.arrows.repeat = verticalRepeat{}
	u.pad.vertical = verticalRepeat{}
	u.padHints(false)
	if u.pad.held != 0 {
		u.pad.drain = true
	}
}
func (u *UI) padHints(on bool) {
	if u.pad.hints != on {
		u.pad.hints = on
		u.refreshFooter()
	}
}
func (u *UI) refreshFooter() {
	text := u.keyboardFooter
	if u.pad.hints {
		switch {
		case u.controllers.rearm != nil && u.controllers.pending == nil:
			text = "Release the captured controls to continue the wizard."
		case u.capturing():
			text = "Release held controls. Press one or hold one + press another. Wait to cancel."
		case u.busy:
			text = "Operation in progress"
		case u.popup:
			text = "D-pad Choose   A Confirm   B Cancel"
		case u.controllers.screen == "basic":
			text = "D-pad Adjust/Row  A Bind/OK  X Invert  Y Clear  B Back  Start Save  LB/RB Page"
		case u.controllers.screen == "advanced":
			text = "D-pad Select  A Bind/OK  Y Clear  B Back  LB/RB Page  Start Save  L3/R3 Scale"
		case u.controllers.screen == "axis":
			text = "D-pad Adjust/Row  A Bind/OK  Y Clear  B Back  LB/RB Page  Start Save"
		case u.menu == "":
			text = "D-pad Select   A Confirm   B Exit   Start Save   L3/R3 UI Scale"
		default:
			text = "D-pad Select/Adjust   A Confirm   B Back   LB/RB Page   Start Save   L3/R3 Scale"
		}
	}
	if u.playlist != nil && !u.popup {
		text = u.playlistFooter()
	}
	if u.Footer.GetText(false) != text {
		u.Footer.SetText(text)
	}
}
