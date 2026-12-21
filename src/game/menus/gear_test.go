package menus

import (
	"gunship2000-assets/game/render3d"
	"testing"
)

func TestDisplayGearSupport(t *testing.T) {
	for _, floor := range []int{0, 360, 1270} {
		for _, bottom := range []int{0, -16, -24, -36, -40, -80} {
			for _, slope := range []int{0, 6} {
				if bottom == 0 && slope > 0 {
					continue
				}
				last := floor
				for h := floor + 2; h <= floor+180; h++ {
					y := h + gearLift(h, floor, floor+slope, bottom)
					if y+bottom < floor+slope || y < last || h == floor+2 && y+bottom != floor+slope+2 || h == floor+180 && y != h {
						t.Fatal(floor, bottom, slope, h, y)
					}
					last = y
				}
			}
		}
	}
}

func TestParkedInstanceIsolation(t *testing.T) {
	c := mastFixture(t, 1, "land")
	p := c.Rendering
	e := &p.Initialized.Entities[0]
	e.FlightSlot = 0
	e.Participation = 1
	e.ModelID = 123
	e.AircraftID = 2
	floor, ok := p.parkingFloor(e.Pose.H0, e.Pose.H1, p.Initialized.ContactObjects())
	if !ok {
		t.Fatal("floor")
	}
	s := p.Scene
	s.Instances = []render3d.Instance{{ID: e.ID, ModelID: 123, Pose: render3d.Pose{H0: e.Pose.H0, H1: e.Pose.H1, Height: uint16(floor + 2)}}}
	before := s.Instances[0]
	q, changed := p.supportFlight(s, false)
	if !changed || s.Instances[0] != before || int16(q.Instances[0].Height) < floor+42 {
		t.Fatal("skids", before, q.Instances)
	}
	s.Instances[0].Height += 200
	if _, changed = p.supportFlight(s, false); changed {
		t.Fatal("airborne")
	}
}
