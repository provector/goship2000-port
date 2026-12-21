package atmosphere

import (
	"math"
	"testing"
)

func TestProfileDefaultsAndMigration(t *testing.T) {
	a := Defaults()
	if a.Independent() != Trials() || a.Legacy()[2] != (Profile{.4 * Reference, Reference, 50, "Smooth"}) || Trials()[2] != (Profile{0, 24576, 65, "Smooth"}) || Trials()[3] != (Profile{0, 16384, 90, "Smooth"}) {
		t.Fatal("stock or Limited drift")
	}
	a.Maximum = 51
	a.Divergence = 13
	a.Profiles = a.Independent()
	if a.Profiles[1].Maximum != 44.37 || a.Profiles[3].Maximum != 57.63 {
		t.Fatal(a)
	}
	a.Profiles[1].Maximum = 0
	a.Profiles[1].Start = 0
	a.Profiles[1].Full = 0
	if a.Normalized() != a || a.Independent()[2].Maximum != 51 {
		t.Fatal("zero or coupling")
	}
	for _, name := range Curves {
		p := Profile{Curve: name}
		prev := 0.
		for i := range 101 {
			w := p.Weight(float64(i) / 100)
			if math.IsNaN(w) || w < prev || w > 1 || i == 0 && w != 0 || i == 100 && w != 1 {
				t.Fatal(name, i, w)
			}
			prev = w
		}
	}
}
