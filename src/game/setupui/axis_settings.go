package setupui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/controllers"
)

const thresholdID = "axis_button_threshold"

func isAxis(id string) bool { a, ok := controllers.ActionByID(id); return ok && a.Axis }

func adjustLevel(key tcell.Key, n, lo, hi int) (int, bool) {
	switch key {
	case tcell.KeyLeft:
		n--
	case tcell.KeyRight:
		n++
	case tcell.KeyPgDn:
		n -= 10
	case tcell.KeyPgUp:
		n += 10
	case tcell.KeyHome:
		n = lo
	case tcell.KeyEnd:
		n = hi
	default:
		return n, false
	}
	return max(lo, min(hi, n)), true
}

func levelFill(n, lo, hi, width int) string {
	var b strings.Builder
	for i := 0; i < width; i++ {
		fill := (n-lo)*width - i*(hi-lo)
		switch {
		case fill >= hi-lo:
			b.WriteRune('█')
		case fill*5 >= 4*(hi-lo):
			b.WriteRune('▓')
		case fill*5 >= 2*(hi-lo):
			b.WriteRune('▒')
		default:
			b.WriteRune('░')
		}
	}
	return b.String()
}

func (u *UI) axisLevel(id string) (int, int, int) {
	if id == thresholdID {
		c := controllers.Config{AxisButtonThreshold: u.controllers.draftThreshold}
		return c.ButtonThreshold(), 10, 95
	}
	return u.controllers.draft.Deadzone(id), 0, 50
}

const (
	axisThresholdRow = 3
	axisFirstBinding = 4
	axisSave         = axisFirstBinding + len(controllers.SplitAxes)
)

func (u *UI) levelID(row int) (string, bool) {
	if u.controllers.screen == "basic" {
		id, ok := basicIDAt(row)
		return id, ok && isAxis(id)
	}
	if u.controllers.screen == "axis" {
		if row == axisThresholdRow {
			return thresholdID, true
		}
		if row >= axisFirstBinding && row < axisSave {
			return controllers.SplitAxes[row-axisFirstBinding].ID, true
		}
	}
	return "", false
}

func (u *UI) moveAxisRow(step int) {
	t := u.controllers.table
	row, _ := t.GetSelection()
	row += step
	if row < 2 || row >= t.GetRowCount() {
		return
	}
	t.Select(row, 0)
}

const (
	axisSliderMinBar      = 20
	axisSliderPrefix      = 5 // Three digits, percent sign and space.
	axisSliderRightMargin = 3
)

type axisSlider int

func (v axisSlider) text(barWidth int) string {
	return fmt.Sprintf("%3d%% %s", v, levelFill(int(v), 0, 100, barWidth))
}

func (u *UI) showAxisLevel(t *tview.Table, row, col int, id string) {
	value, _, _ := u.axisLevel(id)
	slider := axisSlider(value)
	t.SetCell(row, col, cc(slider.text(axisSliderMinBar), true).SetTextColor(white).SetReference(slider))
}

func (u *UI) setAxisLevel(row, col int, id string, n int) {
	c := u.controllers
	if id == thresholdID {
		c.draftThreshold = n
	} else {
		original := c.session.Profiles[c.draft.ID]
		if _, configured := original.Deadzones[id]; !configured && n == original.Deadzone(id) {
			// Restoring the displayed default must also restore legacy transfer
			// behavior, which depends on the absence of an explicit setting.
			delete(c.draft.Deadzones, id)
		} else {
			if c.draft.Deadzones == nil {
				c.draft.Deadzones = map[string]int{}
			}
			c.draft.Deadzones[id] = n
		}
	}
	u.showAxisLevel(c.table, row, col, id)
}
func (u *UI) openAxisLevel(row, col int, id string) {
	value, lo, hi := u.axisLevel(id)
	f := tview.NewForm()
	f.SetBackgroundColor(amber)
	f.SetLabelColor(yellow).SetFieldTextColor(white).SetFieldBackgroundColor(blue).SetButtonTextColor(yellow).SetButtonBackgroundColor(blue)
	f.SetBorder(true).SetTitle("Deadzone")
	if id == thresholdID {
		f.SetTitle("Axis Button Threshold")
	}
	f.AddInputField(fmt.Sprintf("Percent (%d–%d)", lo, hi), strconv.Itoa(value), 4, nil, nil)
	f.AddButton("Apply", func() {
		n, err := strconv.Atoi(f.GetFormItem(0).(*tview.InputField).GetText())
		if err != nil || n < lo || n > hi {
			f.SetTitle(fmt.Sprintf("Enter %d–%d", lo, hi))
			return
		}
		u.setAxisLevel(row, col, id, n)
		u.closeControllerPopup()
	})
	f.AddButton("Cancel", u.closeControllerPopup)
	f.SetCancelFunc(u.closeControllerPopup)
	buttonArrows(f)
	u.controllers.levelForm = f
	u.controllerOverlay(f, 48, 9)
}
func (u *UI) advancedAxisTable() {
	c := u.controllers
	c.screen = "axis"
	u.helpPanel.buttonPreviewAxis = ""
	t := u.controllerTable("Advanced Axis - draft")
	for row := 2; row <= axisSave; row++ {
		for col := 0; col < 3; col++ {
			t.SetCell(row, col, cc("", false))
		}
	}
	namedColumns(t, []string{"Action", "Assignment", "Deadzone"})
	t.SetCell(2, 0, cc("<-- Back", true))
	t.SetCell(axisThresholdRow, 0, cc("Axis Button Threshold", true))
	u.showAxisLevel(t, axisThresholdRow, 2, thresholdID)
	for i, d := range controllers.SplitAxes {
		row := axisFirstBinding + i
		t.SetCell(row, 0, cc(d.Label, true))
		t.SetCell(row, 1, cc(u.bindingText(d.ID), true))
		u.showAxisLevel(t, row, 2, d.ID)
	}
	t.SetCell(axisSave, 0, cc("<Save>", true))
	t.SetSelectionChangedFunc(func(row, col int) {
		switch {
		case row <= 2:
			u.controllerHelp("Return to the controller menu. SETUP asks before leaving with unsaved edits.")
		case row == axisThresholdRow:
			u.controllerHelp("New axis buttons release five points below activation. Left/Right adjusts, Enter edits.")
		case row == axisSave:
			u.controllerHelp("Keep these settings in SETUP. Choose Save & Exit on the main menu to use them in the game.")
		default:
			d := controllers.SplitAxes[row-axisFirstBinding]
			help := u.bindingText(d.ID) + " | Enter: assign   Left/Right: deadzone\nStart at rest, move fully, then release."
			if u.pad.hints {
				help = u.bindingText(d.ID) + " | A: assign   Y: clear   Left/Right: deadzone\nStart at rest, move fully, then release."
			}
			if d.Axis == "flight.collective" {
				help += " In Realistic flight, absolute collective rests at midpoint."
			}
			u.controllerHelp(help)
		}
	})
	t.SetSelectedFunc(func(row, col int) {
		switch row {
		case 2:
			u.requestControllerBack()
		case axisSave:
			u.finishControllerEditor(true)
		case axisThresholdRow:
			u.openAxisLevel(row, 2, thresholdID)
		default:
			c.returnRow, c.returnCol = row, 0
			c.returnOffset, _ = t.GetOffset()
			u.beginCapture(controllers.SplitAxes[row-axisFirstBinding].ID)
		}
	})
	t.Select(2, 0)
}
