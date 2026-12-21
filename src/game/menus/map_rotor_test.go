package menus

import (
	"bytes"
	"fmt"
	"gunship2000-assets/game/cockpit"
	"testing"
)

func TestPlayerMapRotor(t *testing.T) {
	for _, id := range []int{0, 1} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			c := mastFixture(t, id, "land")
			jFinishFade(t, c)
			p, a := c.Rendering, c.Office.Assets.Cockpit
			p.modernLongbow = id == 1
			jStep(t, c, 2)
			if p.Flight.PrimaryMFD == 5 {
				p.applyFlightCommand(6, a)
				jStep(t, c, 1)
			}
			if id == 1 {
				p.applyFlightCommand(7, a)
			}
			if id == 1 {
				a = a.Longbow
			}
			d := a.Definitions["APA"].Parameters
			region := func(dst []byte, x, y int) []byte {
				var b []byte
				for i := y - 9; i <= y+9; i++ {
					b = append(b, dst[i*320+x-9:i*320+x+10]...)
				}
				return b
			}
			snap := func() cockpit.Inputs {
				_, in, _, _ := p.displaySnapshot()
				if in.Map == nil || !in.PrimaryMap || !in.Map.DrawOwnship || id == 1 && !in.SecondaryMap {
					t.Fatal("map unavailable", in.PrimaryMFD, in.SecondaryMFD, p.Flight.Steps)
				}
				return in
			}
			draw := func(in cockpit.Inputs) []byte {
				frame := make([]byte, 64000)
				if err := cockpit.Compose(frame, a, in); err != nil {
					t.Fatal(err)
				}
				return frame
			}
			// Reconstruct only the ownship from the native vector definitions.
			// A moving body, a static shadow or heading-only blades must all fail.
			for _, heading := range []uint16{0, 10922, 32768} {
				for k := 0; k <= id; k++ {
					m := *snap().Map
					m.Heading = heading
					m.SweepPhase = 15000
					actual, want := make([]byte, 64000), make([]byte, 64000)
					def := a.Definitions["APA"]
					if err := a.DrawMap(actual, def, k != 0, m); err != nil {
						t.Fatal(err)
					}
					m.DrawOwnship = false
					if err := a.DrawMap(want, def, k != 0, m); err != nil {
						t.Fatal(err)
					}
					x, y := int(d[40+6*k]), int(d[41+6*k])
					a.DrawVectors(want, a.MapVectors["map-07aa"], x, y, heading, 8, 31, cockpit.Full)
					blades := a.MapVectors["map-079d"]
					for _, v := range blades {
						v.Colour = 0
						a.DrawVectors(want, []cockpit.Vector{v}, x+1, y+1, heading+15000, 8, 0, cockpit.Full)
					}
					a.DrawVectors(want, blades, x, y, heading+15000, 8, 31, cockpit.Full)
					if !bytes.Equal(actual, want) {
						t.Fatalf("ownship body, rotor or shadow at %d, display %d", heading, k)
					}
				}
			}
			last := snap()
			start := last.Map.SweepPhase
			for i := range 5 {
				jStep(t, c, 1)
				in := snap()
				if in.Map.SweepPhase != last.Map.SweepPhase+5000 || snap().Map.SweepPhase != in.Map.SweepPhase {
					t.Fatalf("step %d sweep %d -> %d", i, last.Map.SweepPhase, in.Map.SweepPhase)
				}
				// Use one state with two successive phases to exclude map motion,
				// contacts, blink and heading changes as sources of pixel differences.
				ref := *in.Map
				ref.SweepPhase = last.Map.SweepPhase
				old := in
				old.Map = &ref
				first, second := draw(old), draw(in)
				if !bytes.Equal(second, draw(snap())) {
					t.Fatal("redraw changed image")
				}
				for k := 0; k <= id; k++ {
					x, y := int(d[40+6*k]), int(d[41+6*k])
					if bytes.Equal(region(first, x, y), region(second, x, y)) {
						t.Fatal("frozen MFD", k, i)
					}
				}
				last = in
			}
			p.Paused = true
			if err := c.AdvanceRendering(.1); err != nil {
				t.Fatal(err)
			}
			if snap().Map.SweepPhase != last.Map.SweepPhase {
				t.Fatal("advanced during pause")
			}
			p.Paused = false
			if err := c.openGPS(); err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				g := p.GPS
				if i == 1 {
					if err := c.handleGPS(Actions{GPSKey: "space"}); err != nil {
						t.Fatal(err)
					}
				}
				if g.Low != (i == 1) {
					t.Fatal("scale", i)
				}
				x, y := g.Pixel(g.Poses[0])
				if !bytes.Equal(c.gpsFrame(), c.gpsFrame()) {
					t.Fatal("unstable GPS")
				}
				before := region(c.gpsFrame(), x, y)
				if _, err := c.consumeGPSTick(); err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(before, region(c.gpsFrame(), x, y)) {
					t.Fatal("frozen GPS", i, x, y)
				}
			}
			c.closeGPS()
			if snap().Map.SweepPhase != start+7*5000 {
				t.Fatal("GPS inset or return", snap().Map.SweepPhase)
			}
			jStep(t, c, 1)
			if snap().Map.SweepPhase != start+8*5000 {
				t.Fatal("resume")
			}
		})
	}
}
