package menus

import "time"

// Native key presses become existing logical pointer operations before
// recording. Film axes and controller inputs keep their original interpretation.
type gpsArrow struct {
	direction, sent int
	start           time.Duration
}

func (a *gpsArrow) step(now time.Duration, minus, plus bool, speed int) int {
	if minus == plus {
		*a = gpsArrow{}
		return 0
	}
	d := 1
	if minus {
		d = -1
	}
	if a.direction != d {
		*a = gpsArrow{direction: d, start: now}
		return d
	}
	elapsed := now - a.start - 200*time.Millisecond
	if elapsed < 0 {
		return 0
	}
	total := 1 + int(elapsed*time.Duration(3*speed)/time.Second)
	n := total - a.sent
	a.sent = total
	return d * min(32, max(0, n))
}
