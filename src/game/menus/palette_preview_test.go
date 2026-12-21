package menus

import (
	r "gunship2000-assets/game/render3d"
	"reflect"
	"testing"
)

func TestVisibilityPalettePreview(t *testing.T) {
	a, _ := benchmarkScenes(t)
	rr, err := r.New(a.World)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"EURO9", "GULF5", "PHIL1", "ANTC3"} {
		for _, base := range []string{"DAY", "GREY", "DARK"} {
			s := r.Scene{World: id, PaletteBank: base}
			dac, err := rr.NewPaletteState(s, a.Cockpit.NightPalette)
			if err != nil {
				t.Fatal(err)
			}
			for i := range 4 {
				dac.Advance(16, uint64(i), nil)
			}
			p := RenderingPreview{Scene: s, Renderer: rr, PaletteState: dac}
			saved := *dac
			for _, v := range []string{"Poor", "Good", "Limited", "Excellent", "Automatic"} {
				p.atmosphere.Force = v
				b := s
				if base != "DARK" && v != "Automatic" {
					b.PaletteBank = "DAY"
					if v == "Poor" || v == "Limited" {
						b.PaletteBank = "GREY"
					}
				}
				want, err := rr.NewPaletteState(b, a.Cockpit.NightPalette)
				if err != nil {
					t.Fatal(err)
				}
				for i := range 4 {
					want.Advance(16, uint64(i), nil)
				}
				if !reflect.DeepEqual(p.displayColours(), want.Colours()) || saved != *dac || p.Scene.PaletteBank != base {
					t.Fatal(id, base, v)
				}
			}
		}
	}
}
