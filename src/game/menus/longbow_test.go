package menus

import (
	"bytes"
	"reflect"
	"testing"
)

func TestLongbowDisplayIsolation(t *testing.T) {
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	p, a := c.Rendering, c.Office.Assets.Cockpit
	p.modernLongbow = true
	key := "APA_CPIT.PIC"
	if a.Longbow == nil || a.Longbow == a || !bytes.Equal(a.Images[key].FullMask, a.Longbow.Images[key].FullMask) || bytes.Equal(a.Images[key].Pixels, a.Longbow.Images[key].Pixels) {
		t.Fatal("panel identity or windshield")
	}
	// Concept 5 starts on row 107 at x=92. Everything above it is the stock canopy.
	if !bytes.Equal(a.Images[key].Pixels[:34332], a.Longbow.Images[key].Pixels[:34332]) {
		t.Fatal("overhead changed")
	}
	d := a.Longbow.Definitions["APA"].Parameters
	if !reflect.DeepEqual(d[40:52], []int16{118, 165, 88, 144, 149, 186, 210, 165, 180, 144, 241, 186}) || d[16] != 302 || d[17] != 184 || d[20] != 268 || d[21] != 186 || d[38] != 280 || d[39] != 158 || d[18] != -1 || d[22] != -1 || d[24] != -1 || d[26] != -1 || d[41] != d[47] || d[44] >= d[48] || d[45] >= 200 || d[51] >= 200 {
		t.Fatal("dual apertures")
	}
	// These are the hand-painted right MPD keys and the tucked lamp corner.
	panel := a.Longbow.Images[key].Pixels
	if panel[139*320+187] != 55 || panel[149*320+245] != 231 || panel[194*320+191] != 227 {
		t.Fatal("Concept 5 right bezel was covered by a donor instrument")
	}
	for _, k := range []int{159*320 + 13, 159*320 + 14, 160*320 + 13} {
		if panel[k] != a.Images[key].Pixels[k] {
			t.Fatal("lamp over canopy rim")
		}
	}
	// Page 5 is a rectangular contact plot. The Apache's standalone circular
	// surround must not be copied behind the centre dot or edge graduations.
	blank := bytes.Repeat([]byte{199}, 320*200)
	want := bytes.Clone(blank)
	want[165*320+210] = 10
	for i := 0; i <= 6; i += 2 {
		want[165*320+180+i] = 2
		want[165*320+241-i] = 2
		want[(144+i)*320+210] = 2
		want[(186-i)*320+210] = 2
	}
	if err := a.Longbow.DrawThreatBackground(blank, 1, 6); err != nil || !bytes.Equal(blank, want) {
		t.Fatal("rectangular scope", err)
	}
	if p.Flight.SystemFlags&1 != 0 {
		t.Fatal("alternate aircraft")
	}
	press, _ := mappedPress(c, "view.secondary_mfd")
	pad := (&inputLatch{}).Read(press)
	if !reflect.DeepEqual(pad.FlightCommands, []int{7}) {
		t.Fatal("controller")
	}
	for _, input := range []int{7, pad.FlightCommands[0]} {
		p.rightPage = 5
		old := p.FilmCheckpoint()
		for i := int16(0); i <= 5; i++ {
			p.applyFlightCommand(input, a)
			_, in, _, _ := p.displaySnapshot()
			if in.SecondaryMFD != i || in.SecondaryMap != (i == 0) || in.PrimaryMFD != p.Cockpit.PrimaryMFD {
				t.Fatal("independent page", i)
			}
			p.Dirty = true
			c.Frame(false)
			if p.Error != nil {
				t.Fatal(p.Error)
			}
			if group := compareFilmCheckpoint(old, p.FilmCheckpoint()); group != "" {
				t.Fatal("page changed canonical state", group)
			}
		}
	}
	p.rightPage = 4
	p.Cockpit.Damage[0] |= 4
	_, in, _, _ := p.displaySnapshot()
	if in.SecondaryMFD != -2 {
		t.Fatal("failed display")
	}
	p.Cockpit.Damage[0] &^= 4
	p.applyFlightCommand(6, a)
	if p.rightPage != 4 || p.Flight.PrimaryMFD != 1 {
		t.Fatal("primary")
	}
	for _, act := range []Actions{{ViewKey: 2}, {ViewKey: 5}, {ViewKey: 1}, {GPSOpen: true}, {ViewKey: 1}, {Cancel: true}, {Cancel: true}} {
		if err := c.Handle(act); err != nil {
			t.Fatal(err)
		}
	}
	_, in, _, _ = p.displaySnapshot()
	if p.GPS != nil || in.CameraMode != 0 || in.SecondaryMFD != 4 {
		t.Fatal("return")
	}
	snap, err := p.copyPointScene()
	if err != nil || snap.rightPage != 4 || !snap.modernLongbow {
		t.Fatal("point snapshot", err)
	}
	p.modernLongbow = false
	_, in, _, _ = p.displaySnapshot()
	if in.SecondaryMFD != p.Cockpit.SecondaryMFD || p.panelAssets(a, in) != a {
		t.Fatal("original")
	}
}
