package menus

import (
	"bytes"
	"gunship2000-assets/game/cockpit"
	"testing"
)

func TestLongbowMovingInstruments(t *testing.T) {
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	p, a := c.Rendering, c.Office.Assets.Cockpit.Longbow
	p.modernLongbow = true
	_, in, _, _ := p.displaySnapshot()
	in.HUD = true
	in.CameraMode = 0
	in.Arrangement = 0
	in.SecondaryMFD = 5
	in.Damage = [10]byte{}
	in.AttitudeMatrix = [3]int16{0, 16384, 0}
	in.ContactAvionics = &cockpit.ContactAvionicsInputs{}
	in.Bars = &cockpit.BarInputs{FuelDivisor: 100}
	render := func(v cockpit.Inputs) []byte {
		img := make([]byte, 64000)
		if e := cockpit.Compose(img, a, v); e != nil {
			t.Fatal(e)
		}
		return img
	}
	b := render(in)
	check := func(name string, v cockpit.Inputs, x, y, w, h int) {
		q := render(v)
		n := 0
		for j := y; j < y+h; j++ {
			for i := x; i < x+w; i++ {
				if b[320*j+i] != q[320*j+i] {
					n++
				}
			}
		}
		t.Log(name, x, y, w, h, n)
		if n == 0 {
			t.Error(name, "static")
		}
	}
	for _, m := range [][3]int16{{4000, 16384, 0}, {-4000, 16384, 0}, {0, 11585, 11585}, {0, 11585, -11585}, {2000, 14000, 8192}} {
		v := in
		v.AttitudeMatrix = m
		check("horizon", v, 263, 143, 34, 28)
	}
	for i := range 2 {
		v := in
		s := *v.Bars
		s.Current[i] = 16
		v.Bars = &s
		check("engine", v, 50+5*i, 178, 2, 16)
	}
	v := in
	v.Bars = &cockpit.BarInputs{FuelDivisor: 100, FuelNumerator: 100, LoadOrdinal: 32}
	check("fuel", v, 31, 178, 4, 21)
	check("load", v, 69, 166, 4, 27)
	v = in
	v.Height += 27
	v.Vertical += 64
	v.Heading += 16000
	check("altitude", v, 285, 172, 35, 27)
	check("speed", v, 253, 174, 32, 25)
	check("heading", v, 102, 108, 20, 7)
	v = in
	v.Rotor = 1
	check("rotor", v, 64, 160, 4, 4)
	v = in
	v.Damage[0] = 1
	check("damage", v, 130, 114, 13, 7)
	v = in
	v.ContactAvionics = &cockpit.ContactAvionicsInputs{ThreatZoom: 6, ThreatPoints: []cockpit.ContactPoint{{X: 5, Y: 5, Colour: 12}}}
	check("contact", v, 215, 170, 1, 1)
	check("range", v, 180, 144, 62, 43)
	if !bytes.Equal(b, render(in)) {
		t.Fatal("level restoration")
	}
	for i := 0; i < 8; i++ {
		v := in
		v.AircraftID = i
		if (p.panelAssets(c.Office.Assets.Cockpit, v) == a) != (i == 1) {
			t.Fatal(i)
		}
	}
}

func TestLongbowDefencePanel(t *testing.T) {
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	p, a := c.Rendering, c.Office.Assets.Cockpit
	p.modernLongbow = true
	_, in, _, _ := p.displaySnapshot()
	in.HUD = true
	in.CameraMode = 0
	in.Arrangement = 0
	panel := a.Longbow.Images["APA_CPIT.PIC"].Pixels
	apa := a.Images["APA_CPIT.PIC"].Pixels
	var last []byte
	for _, on := range []bool{false, true, false} {
		v := cockpit.DefenseInputs{}
		in.ContactAvionics = &cockpit.ContactAvionicsInputs{}
		if on {
			v.Chaff = 30
			v.Flares = 60
			v.IRActive = 10
			in.ContactAvionics.WarningFlags = 0xc4
			v.RadarSignature = 1
		}
		in.Defense = &v
		frame := make([]byte, 64000)
		if err := cockpit.Compose(frame, a.Longbow, in); err != nil {
			t.Fatal(err)
		}
		for _, buf := range [][]byte{panel, frame} {
			for x := 40; x < 50; x++ {
				if buf[172*320+x] != apa[156*320+x-39+267] {
					t.Fatal("broken FL label", x)
				}
			}
			for x := 23; x <= 36; x++ {
				if buf[175*320+x] != panel[176*320+x] {
					t.Fatal("jammer seam", x)
				}
			}
		}
		if last != nil {
			for _, box := range [][4]int{{50, 160, 11, 6}, {50, 168, 11, 6}, {24, 149, 11, 23}, {14, 160, 6, 6}, {14, 168, 6, 6}} {
				x, y, w, h := box[0], box[1], box[2], box[3]
				changed := false
				for j := 0; j < h; j++ {
					k := (y+j)*320 + x
					changed = changed || !bytes.Equal(last[k:k+w], frame[k:k+w])
				}
				if !changed {
					t.Error("static", box)
				}
			}
		}
		last = frame
	}
}
