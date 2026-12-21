package setupui

import (
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const initialRepeatDelay = 380 * time.Millisecond

type verticalRepeat struct {
	start, next time.Time
}

func (r *verticalRepeat) begin(now time.Time) {
	r.start = now
	r.next = now.Add(initialRepeatDelay)
}

func (r *verticalRepeat) step(now time.Time) bool {
	if r.next.IsZero() || now.Before(r.next) {
		return false
	}
	interval := 110 * time.Millisecond
	switch held := now.Sub(r.start); {
	case held >= 2*time.Second:
		interval = 35 * time.Millisecond
	case held >= time.Second:
		interval = 65 * time.Millisecond
	}
	// Schedule from the current sample. A delayed poll can move one row.
	r.next = now.Add(interval)
	return true
}

type keyboardArrows struct {
	repeat        verticalRepeat
	held, managed uint8
}

func (u *UI) resetNavigationRepeat() {
	u.arrows.repeat = verticalRepeat{}
	u.arrows.managed |= u.arrows.held
	u.pad.vertical = verticalRepeat{}
	if u.pad.held != 0 {
		u.pad.drain = true
	}
}

func (u *UI) verticalNavigationAllowed() bool {
	if u.popup || u.busy || u.capturing() {
		return false
	}
	switch u.App.GetFocus().(type) {
	case *tview.List, *tview.Table:
		return true
	}
	return false
}

// SDL supplies physical edges. Host repeat is retained for other owners, such
// as modal lists. A key held through a transition stays consumed until key-up.
func (u *UI) verticalKey(key tcell.Key, down, repeated bool, now time.Time) {
	bit, direction := uint8(1), -1
	if key == tcell.KeyDown {
		bit, direction = 2, 1
	}
	a := &u.arrows
	if !down {
		a.held &^= bit
		a.managed &^= bit
		a.repeat = verticalRepeat{}
		return
	}
	if repeated {
		if a.held&bit != 0 && a.managed&bit == 0 {
			u.widgetKey(key)
		}
		return
	}

	u.keyboardActivity()
	a.held |= bit
	if !u.verticalNavigationAllowed() {
		u.widgetKey(key)
		return
	}
	a.managed |= bit
	a.repeat = verticalRepeat{}
	if a.held != bit {
		return
	}
	a.repeat.begin(now)
	u.padRow(direction)
}

func (u *UI) tickVerticalKey(now time.Time) {
	if u.verticalNavigationAllowed() && u.arrows.repeat.step(now) {
		direction := -1
		if u.arrows.held == 2 {
			direction = 1
		}
		u.padRow(direction)
	}
}
