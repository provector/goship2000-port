//go:build !headless || gl1

package glterrain

import (
	"github.com/ebitengine/purego"
	"time"
	"unsafe"
)

// Optional instrumentation. No availability polling loop and no waiting
// when the queue is full. All access belongs to the current context.
type drawClock struct {
	ids         [4]uint32
	head, count int
	ms          float64
	at          time.Time
}

func (d *Device) initClock(get Lookup) bool {
	if !d.ES {
		return bind(&d.timers, get) == nil
	}
	p := get("glGetStringi")
	if p == nil {
		return false
	}
	var ext func(uint32, uint32) string
	purego.RegisterFunc(&ext, uintptr(p))
	var n int32
	d.GetIntegerv(0x821d, &n)
	for i := range n {
		if ext(0x1f03, uint32(i)) == "GL_EXT_disjoint_timer_query" {
			return bind(&d.timers, func(k string) unsafe.Pointer { return get(k + "EXT") }) == nil
		}
	}
	return false
}
func (d *Device) ResetClock() {
	c := &d.clock
	if c.ids[0] != 0 {
		d.DeleteQueries(int32(len(c.ids)), &c.ids[0])
	}
	*c = drawClock{}
}
func (d *Device) disjoint() bool {
	if !d.ES {
		return false
	}
	var bad int32
	d.GetIntegerv(0x8fbb, &bad)
	return bad != 0
}

// DrawMeasured includes sky, geometry and the per-frame instance stream,
// excluding palette preparation, raylib composition, swap and pacing.
func (t *Target) DrawMeasured(a Batch) float64 {
	return t.d.Measure(func() { t.Draw(a, 0) })
}
func (d *Device) Measure(draw func()) float64 {
	if !d.Timed {
		draw()
		return 0
	}
	c := &d.clock
	if d.disjoint() {
		d.ResetClock()
	}
	if c.ids[0] == 0 {
		d.GenQueries(int32(len(c.ids)), &c.ids[0])
		if c.ids[0] == 0 {
			d.Timed = false
			draw()
			return 0
		}
	}
	now := time.Now()
	for c.count > 0 {
		id := c.ids[c.head]
		var ready uint32
		d.GetQueryObjectuiv(id, 0x8867, &ready)
		if ready == 0 {
			break
		}
		var ns uint64
		d.GetQueryObjectui64v(id, 0x8866, &ns)
		if d.disjoint() {
			d.ResetClock()
			draw()
			return 0
		}
		if ns > 0 && ns < 10e9 {
			sample := float64(ns) / 1e6
			if c.at.IsZero() || now.Sub(c.at) > time.Second {
				c.ms = sample
			} else {
				c.ms += (sample - c.ms) * .1
			}
			c.at = now
		}
		c.head = (c.head + 1) % len(c.ids)
		c.count--
	}
	if c.count < len(c.ids) {
		d.StartQuery(c.ids[(c.head+c.count)%len(c.ids)])
		draw()
		d.StopQuery()
		c.count++
	} else {
		draw()
	}
	if now.Sub(c.at) > time.Second {
		return 0
	}
	return c.ms
}
