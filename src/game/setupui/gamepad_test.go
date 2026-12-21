package setupui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/internal/setupwindow"
)

// Sample full raw and SDL-mapped snapshots together. Deliberately use a
// different physical index from the SDL button number to catch path mixing.
type padDriver struct {
	u     *UI
	raw   controllers.Snapshot
	pads  []setupwindow.Gamepad
	now   time.Time
	scale int
}

func newPadDriver(t *testing.T) *padDriver {
	u := controllerUIForController(t)
	d := &padDriver{u: u, raw: u.controllers.snapshot, pads: []setupwindow.Gamepad{{Instance: 0, Player: 0}}, now: time.Now()}
	d.poll()
	return d
}
func (d *padDriver) poll() {
	d.u.sampleNavigation(d.raw, true, d.pads, d.now, func(delta int) { d.scale += delta })
}
func (d *padDriver) edge(b int, down bool) {
	d.raw.States[0].Buttons[(b+1)%16] = down
	if down {
		d.pads[0].Buttons |= 1 << b
	} else {
		d.pads[0].Buttons &^= 1 << b
	}
	d.poll()
}
func (d *padDriver) tap(b int)   { d.edge(b, true); d.edge(b, false) }
func (d *padDriver) arm(row int) { d.u.controllers.table.Select(row, 0); d.tap(padA) }
func (d *padDriver) expect(t *testing.T, id string, b int) {
	t.Helper()
	c := d.u.controllers
	binding, _ := controllers.EffectiveBinding(*c.draft, id)
	if d.u.popup || c.capture != nil || binding.Control == nil || binding.Control.Index != (b+1)%16 {
		t.Fatalf("%s capture=%v popup=%v binding=%+v", id, c.capture != nil, d.u.popup, binding)
	}
}
func TestPadNavigationButtonsRemainAssignable(t *testing.T) {
	for _, b := range []int{padA, padB, padX, padY, padStart, padL3, padR3, padLB, padRB, padUp, padDown, padLeft, padRight} {
		t.Run(fmt.Sprint(b), func(t *testing.T) {
			d := newPadDriver(t)
			u := d.u
			u.openControllerEditor("basic")
			d.arm(9)
			if u.controllers.capture == nil {
				t.Fatal("A initiating capture assigned itself")
			}
			d.tap(b)
			d.expect(t, "menu.selector1", b)
			if r, _ := u.controllers.table.GetSelection(); r != 9 || u.Saved || d.scale != 0 {
				t.Fatal("capture leaked into navigation")
			}
		})
	}
}
func TestPadTimeoutHoldAndConflictDialogs(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	c := u.controllers
	u.openControllerEditor("basic")
	d.arm(9)
	d.edge(padLB, true)
	d.now = c.deadline.Add(5 * time.Second)
	d.poll()
	d.edge(padLB, false)
	d.expect(t, "menu.selector1", padLB)
	d.now = time.Now()
	d.arm(9)
	d.now = c.deadline.Add(time.Second)
	d.poll()
	d.expect(t, "menu.selector1", padLB)
	d.now = time.Now()
	d.arm(10)
	d.edge(padLB, true)
	d.now = c.deadline.Add(3 * time.Second)
	d.poll()
	d.edge(padA, true)
	if c.pending == nil || !u.popup {
		t.Fatal("expected standalone-owner conflict")
	}
	d.edge(padA, false)
	d.tap(padA)
	if c.pending == nil {
		t.Fatal("held modifier leaked through popup")
	}
	d.edge(padLB, false)
	d.tap(padA)
	if u.popup {
		t.Fatal("cannot dismiss conflict")
	}
	c.table.Select(9, 0)
	d.tap(padY)
	d.now = time.Now()
	d.arm(10)
	d.edge(padLB, true)
	d.now = c.deadline.Add(time.Minute)
	d.poll()
	d.edge(padA, true)
	d.edge(padLB, false)
	d.edge(padA, false)
	got, _ := controllers.EffectiveBinding(*c.draft, "menu.selector2")
	if got.Control == nil || got.Control.Modifier == nil || got.Control.Modifier.Index != (padLB+1)%16 {
		t.Fatal(got)
	}
	d.now = time.Now()
	d.arm(9)
	d.tap(padLB)
	if c.pending == nil {
		t.Fatal("expected modifier-owner conflict")
	}
	d.tap(padB)
	if u.popup {
		t.Fatal("B did not dismiss conflict")
	}
}
func TestPadOwnershipAndStickRepeat(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	u.home()
	n := &u.pad
	if _, ok := n.owner(nil, 0); ok {
		t.Fatal("no mapped pad")
	}
	first := setupwindow.Gamepad{Instance: 10, Player: -1}
	second := setupwindow.Gamepad{Instance: 15, Player: 0}
	n.connected = false
	for _, tc := range []struct{ pref, id int32 }{{10, 10}, {-1, 15}} {
		p, _ := n.owner([]setupwindow.Gamepad{first, second}, tc.pref)
		if p.Instance != tc.id {
			t.Fatal(tc, p)
		}
	}
	d.pads = []setupwindow.Gamepad{first, second}
	d.pads[1].Buttons = 1 << padA
	d.poll()
	if u.menu != "" {
		t.Fatal("attachment activated a held control")
	}
	d.pads[1].Buttons = 0
	d.poll()
	d.pads[0].Buttons = 1 << padDown
	d.pads[1].Y = 3000
	d.poll()
	if u.Menu.GetCurrentItem() != 0 || n.hints {
		t.Fatal("other pad or drift navigated")
	}
	d.pads[1].Y = 25000
	d.poll()
	if u.Menu.GetCurrentItem() != 1 || !n.hints {
		t.Fatal("stick did not navigate")
	}
	d.now = d.now.Add(210 * time.Millisecond)
	d.poll()
	if u.Menu.GetCurrentItem() != 1 {
		t.Fatal("premature repeat")
	}
	d.now = d.now.Add(200 * time.Millisecond)
	d.poll()
	if u.Menu.GetCurrentItem() != 2 {
		t.Fatal("missing repeat")
	}
	u.keyboardActivity()
	d.now = d.now.Add(time.Second)
	d.poll()
	if n.hints || u.Menu.GetCurrentItem() != 2 {
		t.Fatal("held stick reclaimed hints")
	}
	d.pads = nil
	d.poll()
	d.pads = []setupwindow.Gamepad{{Instance: 11, Buttons: 1 << padStart}}
	d.poll()
	if u.popup {
		t.Fatal("reconnection activated Start")
	}
}
func TestPadIndependentHOTASAndDraft(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	c := u.controllers
	d.pads = []setupwindow.Gamepad{{Instance: 88, Player: 0}}
	d.poll()
	u.openControllerEditor("basic")
	c.table.Select(4, 0)
	d.tap(padX)
	if !c.draft.Bindings["flight.pitch"].Invert {
		t.Fatal("invert")
	}
	d.tap(padRight)
	if c.draft.Deadzone("flight.pitch") == 0 {
		t.Fatal("deadzone")
	}
	c.table.Select(9, 0)
	d.pads[0].Buttons = 1 << padA
	d.poll()
	d.pads[0].Buttons = 0
	d.poll()
	d.pads[0].Buttons = 1 << padB
	d.poll()
	d.pads[0].Buttons = 0
	d.poll()
	if c.capture == nil {
		t.Fatal("navigation pad became a HOTAS assignment")
	}
	d.raw.States[0].Buttons[7] = true
	d.poll()
	d.raw.States[0].Buttons[7] = false
	d.poll()
	d.expect(t, "menu.selector1", 6)
	d.tap(padStart)
	d.tap(padA)
	if c.draft == nil || u.popup {
		t.Fatal("default Cancel lost draft")
	}
	d.tap(padStart)
	d.tap(padRight)
	d.tap(padA)
	if c.draft != nil || u.Saved || c.session.Profiles[c.session.Selected].Bindings["menu.selector1"].Control == nil {
		t.Fatal("editor save did not retain session")
	}
	u.openControllerEditor("basic")
	c.table.Select(9, 0)
	d.tap(padY)
	d.tap(padB)
	if c.session.Profiles[c.session.Selected].Bindings["menu.selector1"].Control == nil {
		t.Fatal("editor cancel wrote draft")
	}
}
func TestAdvancedPadTableWidthsAndHitAreas(t *testing.T) {
	u := controllerUIForController(t)
	u.openControllerEditor("advanced")
	c := u.controllers
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	table := fullWidthTable(c.table, false)
	for _, width := range []int{80, 96, 128, 192} {
		screen.SetSize(width, 36)
		table.SetRect(0, 0, width, 23)
		table.Draw(screen)
		x, y, w, _ := table.GetInnerRect()
		minCol, maxCol := w, 0
		used := 0
		for i := 0; i < 3; i++ {
			ww := c.table.GetCell(0, i).MaxWidth
			minCol = min(minCol, ww)
			maxCol = max(maxCol, ww)
			if _, col := c.table.CellAt(x+used+ww/2, y+2); col != i {
				t.Fatalf("width=%d col=%d want %d", width, col, i)
			}
			used += ww + 1
		}
		if maxCol-minCol > 1 || used-1 != w {
			t.Fatal(width, minCol, maxCol, w)
		}
	}
	for row, a := range c.actionRows {
		if a.Status != "deferred" {
			c.table.Select(row, 0)
			help := u.Help.GetText(true)
			if !strings.Contains(help, a.Label) || !strings.Contains(help, u.bindingText(a.ID)) {
				t.Fatal(help)
			}
			break
		}
	}
}

func TestPadPagesSlidersAndWizard(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	c := u.controllers
	u.open("sound")
	row := settingRow(t, u, "music_volume")
	u.Table.Select(row, 0)
	u.change(row, "100")
	d.tap(padRight)
	d.tap(padLeft)
	if u.Doc.Config.MusicVolume != 99 {
		t.Fatal(u.Doc.Config.MusicVolume)
	}
	u.open("graphics")
	row = settingRow(t, u, "render_scale")
	u.Table.Select(row, 0)
	d.tap(padLeft)
	if u.popup {
		t.Fatal("choice adjustment left picker open")
	}
	u.openControllerEditor("advanced")
	c.table.SetRect(0, 0, 80, 10)
	d.tap(padRB)
	r, _ := c.table.GetSelection()
	if r <= 2 || c.table.GetCell(r, 0).NotSelectable {
		t.Fatal("page down", r)
	}
	d.tap(padLB)
	if row, _ := c.table.GetSelection(); row != 2 {
		t.Fatal("page up", row)
	}
	d.tap(padB)
	u.openControllerEditor("basic")
	c.table.Select(basicWizard, 0)
	d.tap(padA)
	if !c.wizard || c.captureID != "flight.pitch" {
		t.Fatal("wizard did not start")
	}
	d.raw.States[0].Axes[0] = 1
	d.poll()
	if c.step != 1 || c.captureID != "flight.roll" {
		t.Fatal("axis advanced wrong number of rows")
	}
	d.now = c.deadline.Add(time.Second)
	d.poll()
	if c.wizard || u.popup || c.capture != nil {
		t.Fatal("idle wizard failed to return")
	}
	if r, _ := c.table.GetSelection(); r != basicWizard {
		t.Fatal(r)
	}
}

func TestPadHorizontalCommandsStayOnValueRows(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	u.home()
	d.tap(padRight)
	_, x := u.Menu.GetOffset()
	if x != 0 {
		t.Fatal("horizontal input scrolled the home menu")
	}
	u.open("graphics")
	r := settingRow(t, u, "draw_fps_cpu")
	u.Table.Select(r, 0)
	d.tap(padRight)
	d.tap(padRight)
	if !u.Doc.Config.DrawFPSCPU {
		t.Fatal("held increase reversed the switch")
	}
	d.tap(padLeft)
	d.tap(padLeft)
	if u.Doc.Config.DrawFPSCPU {
		t.Fatal("held decrease reversed the switch")
	}
	u.open("settings")
	r = settingRow(t, u, "amiga_squad_formation_ambience")
	u.Table.Select(r-1, 0)
	d.tap(padDown)
	if row, _ := u.Table.GetSelection(); row != r+1 {
		t.Fatal("navigation stopped on unavailable formation ambience", row)
	}
}
func TestPadCombinationMatrixInEditor(t *testing.T) {
	// Negative values denote analogue triggers at raw axes 0 and 1.
	const lt, rt = -1, -2
	for _, tc := range []struct {
		name          string
		first, second []int
		reject        bool
	}{
		{"standalone modifier", []int{padLB}, []int{padLB, padA}, true},
		{"shared modifier", []int{padLB, padA}, []int{padLB, padB}, false},
		{"shared action", []int{padLB, padA}, []int{padRB, padA}, false},
		{"standalone action", []int{padLB, padA}, []int{padA}, false},
		{"duplicate", []int{padLB, padA}, []int{padLB, padA}, true},
		{"trigger modifier", []int{lt}, []int{lt, padA}, true},
		{"trigger action", []int{padLB, rt}, []int{rt}, false},
	} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", tc.name, reverse), func(t *testing.T) {
				d := newPadDriver(t)
				u := d.u
				c := u.controllers
				u.openControllerEditor("basic")
				d.raw.States[0].Axes[0] = -1
				d.raw.States[0].Axes[1] = 1
				c.connected = false // sample this device at its trigger rest positions on attachment
				d.poll()
				edge := func(b int, down bool) {
					if b >= 0 {
						d.edge(b, down)
						return
					}
					i := -1 - b
					v := -1.0
					if b == rt {
						v = 1
					}
					if down {
						v = -v
					}
					d.raw.States[0].Axes[i] = v
					d.poll()
				}
				assign := func(row int, buttons []int) {
					d.arm(row)
					for _, b := range buttons {
						edge(b, true)
					}
					for i := len(buttons) - 1; i >= 0; i-- {
						edge(buttons[i], false)
					}
				}
				first, second := tc.first, tc.second
				if reverse {
					first, second = second, first
				}
				assign(9, first)
				if u.popup {
					t.Fatal("first binding refused")
				}
				assign(10, second)
				if (c.pending != nil) != tc.reject {
					t.Fatal("unexpected conflict", c.pending)
				}
				if tc.reject {
					d.tap(padA)
				}
				b, _ := controllers.EffectiveBinding(*c.draft, "menu.selector2")
				if (b.Control == nil) != tc.reject || u.popup {
					t.Fatal("incorrect target binding", b)
				}
			})
		}
	}
}

func TestPartialSharedAxisOpening(t *testing.T) {
	for _, held := range []int8{-1, 1} {
		for _, pad := range []bool{false, true} {
			for _, next := range []string{"timeout", "button", "axis"} {
				t.Run(fmt.Sprintf("held%d/pad%t/%s", held, pad, next), func(t *testing.T) {
					d := newPadDriver(t)
					u := d.u
					u.openControllerEditor("basic")
					c := u.controllers
					c.draft.Bindings["nav.open"] = controllers.Binding{Kind: "control", Control: &controllers.Control{Kind: "axis_travel", Index: 3, Rest: 0, Span: 1, Sign: -held}}
					axes := d.raw.States[0].Axes
					axes[3] = .9 * float64(held)
					d.poll()
					if pad {
						d.arm(9)
					} else {
						c.table.Select(9, 0)
						u.widgetKey(tcell.KeyEnter)
					}
					axes[3] = 0
					d.poll()
					if c.capture == nil || c.capture.InProgress() {
						t.Fatal("release started a gesture")
					}
					switch next {
					case "timeout":
						d.now = c.deadline.Add(time.Second)
						d.poll()
						if c.capture != nil {
							t.Fatal("idle timeout lost")
						}
						return
					case "button":
						d.tap(padX)
						d.expect(t, "menu.selector1", padX)
					case "axis":
						axes[3] = .95 * float64(held)
						d.poll()
						axes[3] = 0
						d.poll()
					}
					b, _ := controllers.EffectiveBinding(*c.draft, "menu.selector1")
					if c.capture != nil || b.Control == nil || b.Control.Modifier != nil || next == "axis" && (b.Control.Index != 3 || b.Control.Sign != held) {
						t.Fatalf("fresh assignment %+v", b.Control)
					}
				})
			}
		}
	}
}
