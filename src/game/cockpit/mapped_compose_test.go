package cockpit

import (
	"bytes"
	"testing"
)

func TestComposeMappedMatchesOldPass(t *testing.T) {
	a := hudTestAssets()
	var old, next OverlayScratch
	for _, n := range []int{64000, 256000, 640 * 480, 800 * 600, 1024 * 768, 1280 * 1024} {
		scale := 1
		if n == 256000 {
			scale = 2
		}
		x, y, m, w := make([]byte, n), make([]byte, n), make([]byte, n), make([]byte, n)
		for id := 0; id < 8; id++ {
			for k := 0; k < 4; k++ {
				for _, hud := range []bool{false, true} {
					for i := range x {
						x[i] = byte(i + id)
						m[i] = byte(i >> 4)
					}
					copy(y, x)
					copy(w, m)
					in := Inputs{AircraftID: id, Arrangement: k, HUD: hud, Height: 150, Heading: 0x4321, HUDScale: 128, Vertical: 87, Lateral: -4, Navigation: &NavigationBearing{Active: true, Bearing: 0x4000}}
					if e := old.Draw(x, m, scale, func(d []byte) error { return Compose(d, a, in) }); e != nil {
						t.Fatal(e)
					}
					if e := next.ComposeMapped(y, w, scale, a, in); e != nil {
						t.Fatal(e)
					}
					if !bytes.Equal(x, y) || !bytes.Equal(m, w) {
						t.Fatal(n, id, k, hud)
					}
				}
			}
		}
	}
}
