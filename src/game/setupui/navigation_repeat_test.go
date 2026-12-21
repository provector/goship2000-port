package setupui

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestVerticalRepeatSchedule(t *testing.T) {
	start := time.Unix(123, 0)
	var repeat verticalRepeat
	repeat.begin(start)
	for _, s := range []struct {
		ms   int
		move bool
	}{
		{0, false}, {379, false}, {380, true}, {489, false}, {490, true},
		{999, true}, {1000, false}, {1109, true}, {1173, false}, {1174, true},
		{2020, true}, {2054, false}, {2055, true}, {10000, true}, {10000, false},
		{10034, false}, {10035, true},
	} {
		if got := repeat.step(start.Add(time.Duration(s.ms) * time.Millisecond)); got != s.move {
			t.Fatal(s, got)
		}
	}
}

func TestVerticalNavigationUsesExistingRowSelection(t *testing.T) {
	for _, source := range []string{"keyboard", "D-pad", "stick"} {
		t.Run(source, func(t *testing.T) {
			d := newPadDriver(t)
			u, c := d.u, d.u.controllers
			u.openControllerEditor("advanced")
			start := d.now
			row := func() int { r, _ := c.table.GetSelection(); return r }
			move := func(key tcell.Key, down bool) {
				switch source {
				case "keyboard":
					u.verticalKey(key, down, false, d.now)
				case "D-pad":
					b := padDown
					if key == tcell.KeyUp {
						b = padUp
					}
					d.edge(b, down)
				case "stick":
					d.pads[0].Y = 0
					if down {
						d.pads[0].Y = 30000
						if key == tcell.KeyUp {
							d.pads[0].Y = -30000
						}
					}
					d.poll()
				}
			}
			tick := func(ms int) {
				d.now = start.Add(time.Duration(ms) * time.Millisecond)
				if source == "keyboard" {
					u.tickVerticalKey(d.now)
				} else {
					d.poll()
				}
			}
			first := row()
			move(tcell.KeyDown, true)
			one := row()
			if one <= first || c.table.GetCell(one, 0).NotSelectable {
				t.Fatal(first, one)
			}
			tick(379)
			if source == "keyboard" {
				u.verticalKey(tcell.KeyDown, true, true, d.now)
			}
			if row() != one {
				t.Fatal("repeated too early")
			}
			tick(380)
			if row() <= one {
				t.Fatal("no repeat")
			}
			for ms := 400; ms <= 2600; ms += 10 {
				tick(ms)
			}
			before := row()
			move(tcell.KeyDown, false)
			tick(2650)
			if row() != before {
				t.Fatal("moved after release")
			}
			move(tcell.KeyUp, true)
			reversed := row()
			if reversed >= before {
				t.Fatal("no reversal")
			}
			tick(2800)
			if row() != reversed {
				t.Fatal("reversal inherited speed")
			}
			u.openControllerEditor("advanced")
			first = row()
			tick(4500)
			tick(4500)
			if row() != first {
				t.Fatal("held stroke crossed screen boundary")
			}
			move(tcell.KeyUp, false)
		})
	}
}
