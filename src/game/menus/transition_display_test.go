package menus

import (
	"bytes"
	"gunship2000-assets/game/cockpit"
	"testing"
)

func TestBriefingTransitionCursorPixels(t *testing.T) {
	c := missionController(t)
	c.FadeMilliseconds = 150
	if err := c.enterMission(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 120; i++ {
		c.Office.SetPointer(45+i, 82, true)
		a, err := c.RenderRGBA(true)
		if err != nil {
			t.Fatal(err)
		}
		b, err := c.RenderRGBA(false)
		if err != nil {
			t.Fatal(err)
		}
		visible := !bytes.Equal(a.Pix, b.Pix)
		if c.Screen == ScreenBriefing && c.fade == nil {
			if !visible {
				t.Fatal("cursor missing on interactive briefing")
			}
			c.beginPaperTransition(paperOpening)
			for c.Screen == ScreenPaperTransition {
				if !bytes.Equal(c.Frame(true), c.Frame(false)) {
					t.Fatal("paper cursor")
				}
				if err := c.Tick(); err != nil {
					t.Fatal(err)
				}
			}
			return
		}
		if visible {
			t.Fatalf("pointer exposed during %s at frame %d", c.Screen, i)
		}
		if err := c.Handle(Actions{Inside: true, X: 55 + i, Y: 83, Selector1: true}); err != nil {
			t.Fatal(err)
		}
		if err := c.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("briefing never became interactive")
}

func TestLongbowApertureEdges(t *testing.T) {
	c := mastFixture(t, 1, "land")
	jFinishFade(t, c)
	p, a := c.Rendering, c.Office.Assets.Cockpit.Longbow
	p.modernLongbow = true
	_, in, _, _ := p.displaySnapshot()
	in.HUD = true
	in.CameraMode = 0
	in.Arrangement = 0
	in.Damage = [10]byte{}
	in.ContactAvionics = &cockpit.ContactAvionicsInputs{}
	in.PrimaryMap = true
	in.SecondaryMap = true
	if in.Map == nil {
		t.Fatal("missing atlas")
	}
	base := a.Images["APA_CPIT.PIC"].Pixels
	for _, l := range []int{88, 180} {
		for y := 144; y <= 186; y++ {
			for x := l; x < l+62; x++ {
				if base[y*320+x] != 0x15 {
					t.Fatalf("bare MPD at %d,%d = %x", x, y, base[y*320+x])
				}
			}
		}
	}
	m := *in.Map
	m.Atlas = bytes.Repeat([]byte{9}, 192*144)
	in.Map = &m
	in.Objectives = [2]cockpit.ObjectiveDisplay{} // populated text may legitimately touch the side
	for mode := int16(0); mode <= 5; mode++ {
		in.PrimaryMFD = mode % 5
		in.SecondaryMFD = mode
		for _, prior := range []byte{0, 255} {
			dst := bytes.Repeat([]byte{prior}, 64000)
			if err := cockpit.Compose(dst, a, in); err != nil {
				t.Fatal(err)
			}
			for _, l := range []int{88, 180} {
				page := mode
				if l == 88 {
					page = in.PrimaryMFD
				}
				for y := 143; y <= 187; y++ {
					for x := l - 1; x <= l+62; x++ {
						i := y*320 + x
						if x < l || x >= l+62 || y < 144 || y > 186 {
							if dst[i] != base[i] {
								t.Fatalf("bezel changed at %d,%d page %d", x, y, page)
							}
							continue
						}
						if x > l && x < l+61 && y > 144 && y < 186 {
							continue
						}
						want := byte(0x15)
						switch page {
						case 0:
							want = a.ScenePresentation.ConfirmationRemap[9] + 0x15
						case 4:
							want = a.ScenePresentation.ConfirmationRemap[0x15] + 0x15
						case 5:
							if x == 210 || y == 165 {
								want = 2
							}
						}
						if dst[i] != want {
							t.Fatalf("edge page %d (%d,%d) = %x want %x", page, x, y, dst[i], want)
						}
					}
				}
			}
		}
	}
}

func TestGL6aRecordingOwnerMismatch(t *testing.T) {
	owners := []string{"flight", "mission", "combat", "navigation", "environment", "reference", "pending-hit", "palette", "visual", "modal", "collective-owner", "appearance", "controls-q3"}
	a, b := map[string]string{}, map[string]string{}
	for _, k := range owners {
		a[k] = "a"
		b[k] = "a"
	}
	if s := compareFilmCheckpoint(a, b); s != "" {
		t.Fatal(s)
	}
	for _, k := range owners {
		b[k] = "b"
		if s := compareFilmCheckpoint(a, b); s != k {
			t.Errorf("%s discrepancy attributed to %q", k, s)
		}
		b[k] = "a"
	}
}
