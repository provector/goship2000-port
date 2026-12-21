package menus

import (
	"bytes"
	"os"
	"strings"
	"testing"

	assetdata "gunship2000-assets/game/assets"
	gamestate "gunship2000-assets/game/state"
)

func TestPlayerGPSReturnLabelAndReplacement(t *testing.T) {
	c := mastFixture(t, 0, "pass")
	jFinishFade(t, c)
	act(t, c, Actions{})
	act(t, c, Actions{GPSOpen: true})
	order := func(key string) { t.Helper(); act(t, c, Actions{GPSKey: key}) }
	flyTo := func() { order("f"); act(t, c, Actions{Selector1: true}); order("f") }
	flyTo()
	p := c.Rendering
	if p.GPS.Panel.PlayerReturning || p.GPS.Panel.Control[1] != 3 {
		t.Fatal("ordinary player route")
	}
	order("b")
	want := p.Flight.Navigation[0]
	if !p.GPS.Panel.PlayerReturning || want.Raw[1] != 3 || want.Index() != 1 {
		t.Fatal("B changed controller mode or failed to identify return")
	}
	act(t, c, Actions{Cancel: true})
	if p.GPS != nil {
		t.Fatal("GPS remained open")
	}
	act(t, c, Actions{}) // Release the exit gesture before opening GPS again.
	act(t, c, Actions{GPSOpen: true})
	if !p.GPS.Panel.PlayerReturning || p.Flight.Navigation[0] != want {
		t.Fatal("GPS lost return label or altered route")
	}
	flyTo()
	if p.GPS.Panel.PlayerReturning || p.GPS.Panel.Control[1] != 3 {
		t.Fatal("replacement route retained return label")
	}
}

func TestOutfitMovingObjectiveRoles(t *testing.T) {
	v := outfitTextFixture(t)
	for _, role := range []string{"primary", "secondary"} {
		for _, tc := range []struct {
			kind     int
			endpoint *gamestate.MissionPoint
			want     bool
		}{
			{3, &gamestate.MissionPoint{X: 800}, true}, {3, nil, false}, {3, &gamestate.MissionPoint{X: 4}, false}, {7, &gamestate.MissionPoint{X: 800}, false},
		} {
			o := gamestate.MissionObjective{RawKind: tc.kind, Formation: -1, Name: "Assault Helicopter Group", Point: gamestate.MissionPoint{X: 4}, Endpoint: tc.endpoint}
			v.Mission.Objectives = map[string]gamestate.MissionObjective{role: o}
			got := strings.Join(v.objectiveLines(), " ")
			if strings.Contains(got, " moving") != tc.want {
				t.Errorf("%s %d: %s", role, tc.kind, got)
			}
		}
	}
}

func TestOfficeSelectsFirstOccupiedOnlyWithoutSelection(t *testing.T) {
	c := sourceFrontEnd(t, false)
	s := c.Store.State()
	for i, status := range []gamestate.PilotStatus{gamestate.StatusMIA, gamestate.StatusActive, gamestate.StatusActive} {
		p, e := gamestate.NewPilot()
		if e != nil {
			t.Fatal(e)
		}
		p.Name = []string{"Unavailable", "First eligible", "Later choice"}[i]
		p.Status = status
		if status == gamestate.StatusMIA {
			p.LegacyStatus, p.LegacyRaw[0x56] = 3, 3
		}
		s.Slots[i+1] = p
	}
	if e := c.Store.Commit(s); e != nil {
		t.Fatal(e)
	}
	open := func() {
		t.Helper()
		var e error
		c, e = NewFrontEnd(c.Office.Assets, c.Store)
		if e != nil {
			t.Fatal(e)
		}
	}
	open()
	if c.Store.State().SelectedPilotID != s.Slots[1].ID || c.Office.State.PilotName != "Unavailable" || c.Office.State.Active {
		t.Fatal("display and posted pilot differ")
	}
	officeClick(t, c, 240, 70)
	if c.Mission != nil || c.Screen != ScreenOffice {
		t.Fatal("unavailable pilot permitted to fly")
	}
	c.Screen = ScreenRoster
	c.Highlight = 3
	act(t, c, Actions{Selector1: true})
	rev := c.Store.State().Revision
	reopened, err := gamestate.OpenSaveStore(c.Store.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	c.Store = reopened
	open()
	if c.Store.State().SelectedPilotID != s.Slots[3].ID || c.Office.State.PilotName != "Later choice" || c.Store.State().Revision != rev {
		t.Fatal("established manual posting changed on reopen")
	}
}

func TestCrewSquadNameFollowsEmblemCentre(t *testing.T) {
	c := debriefDisplay(t)
	for _, emblem := range []int{1, 5, 12, 17} {
		c.Debrief.Pilot.Emblem = emblem
		c.Debrief.Pilot.Squadron = ""
		bare := c.crewDebriefFrame()
		left, right := 320, -1
		for y := 141; y < 181; y++ {
			for x := 230; x < 278; x++ {
				if bare[y*320+x] != bare[y*320+229] {
					left, right = min(left, x), max(right, x)
				}
			}
		}
		for _, name := range []string{"Ace", "Retro Works", "Long Range Recon Squadron"} {
			c.Debrief.Pilot.Squadron = name
			got := c.crewDebriefFrame()
			first, last := 320, -1
			for i, pixel := range got {
				if pixel == bare[i] {
					continue
				}
				if i/320 < 182 || i/320 >= 188 {
					t.Fatalf("emblem %d: name changed pixels outside its line", emblem)
				}
				first, last = min(first, i%320), max(last, i%320)
			}
			if first > last || left > right || first+last < left+right || first+last > left+right+1 {
				t.Errorf("emblem %d %q: ink %d..%d, emblem %d..%d", emblem, name, first, last, left, right)
			}
		}
	}
}

func TestOrdnanceHeadingsAndAcceptInk(t *testing.T) {
	root := os.Getenv("GS2000_TEST_PREFLIGHT")
	if root == "" {
		t.Skip("requires prepared aircraft and fonts")
	}
	a, e := assetdata.LoadMissionAssets(root)
	if e != nil {
		t.Fatal(e)
	}
	m := &gamestate.MissionData{SourceWorld: &a.Generation.Worlds[0], Conditions: gamestate.MissionConditions{Temperature: 68}}
	for _, aircraft := range []int{0, 3, 6} {
		row, e := gamestate.InitializeReadinessRow(a, m, aircraft)
		if e != nil {
			t.Fatal(e)
		}
		v, e := NewOrdnanceView(a, m, []gamestate.FlightPilot{{Rank: gamestate.RankCaptain}}, [][36]byte{row}, 0, gamestate.RankCaptain)
		if e != nil {
			t.Fatal(e)
		}
		for _, hover := range []int{-1, len(v.Choices) - 1} {
			frame := v.FrameForHit(hover)
			options := false
			for i, choice := range v.Choices {
				var x, y, ink int
				switch choice.Action {
				case "heading":
					x, y, ink = 236, choice.Rectangle[1]+3, 2
					if i > 0 {
						y++
						options = true
						if bytes.Contains(frame[(y+7)*320+236:(y+7)*320+315], []byte{10}) {
							t.Fatalf("aircraft %d: option ink touches the separator", aircraft)
						}
					}
					for dx := 0; dx < 79; dx++ {
						if frame[(y+6)*320+x+dx] != 2 || frame[(y+5)*320+x+dx] == 2 {
							t.Fatalf("aircraft %d %q underline", aircraft, choice.Text)
						}
					}
				case "back":
					x, y, ink = 261, 180, 12
					if hover == i {
						ink = 15
					}
				default:
					if !options {
						continue
					}
					x, y, ink = 237, choice.Rectangle[1]+4, 10
				}
				mask := make([]byte, 64000)
				if e = a.Fonts[3].Draw(mask, []byte(choice.Text), x, y, 1, 0, 0); e != nil {
					t.Fatal(e)
				}
				for at, v := range mask {
					if v == 1 && (frame[at] != byte(ink) || options && choice.Action != "back" && at/320 >= 177) {
						t.Fatalf("aircraft %d %q missing ink at %d,%d", aircraft, choice.Text, at%320, at/320)
					}
				}
			}
		}
	}
}
