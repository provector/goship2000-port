package menus

import (
	"bytes"
	"reflect"
	"testing"

	assetdata "gunship2000-assets/game/assets"
	gamestate "gunship2000-assets/game/state"
)

func TestPilotPortraitArming(t *testing.T) {
	for _, mode := range []gamestate.MissionType{gamestate.MissionSingle, gamestate.MissionFlight} {
		t.Run(string(mode), func(t *testing.T) {
			c := authoredUIController(t)
			c.simulationProfile = ""
			roster := c.Store.State()
			pilot := roster.SelectedPilot()
			pilot.MissionType = mode
			wantSaves := uint64(3)
			if mode == gamestate.MissionSingle {
				pilot.MissionSaveAllowance = &wantSaves
			} else {
				pilot.LegacyRaw[0x55] = 0x1b // Current Master, previous Senior.
			}
			if err := c.Store.Commit(roster); err != nil {
				t.Fatal(err)
			}
			if err := c.RefreshOffice(); err != nil {
				t.Fatal(err)
			}
			readyMission(t, c)
			s := c.Mission
			before := c.Store.State()
			beforeFinal, err := finalPreflight(s)
			if err != nil {
				t.Fatal(err)
			}
			launch := filmHash(beforeFinal)
			var input windowInput
			gamepad, device := controllerDevice(c)
			viewport := Viewport{Width: 320, Height: 200}
			step := func(b Buttons) {
				t.Helper()
				b.X, b.Y, b.Inside = 304, 90, true
				act(t, c, input.ReadViewport(gamepad.Merge(c, b, .02, 0, 0, b.portraitModifiers, nil), viewport))
			}
			full := Buttons{Backspace: true, portraitModifiers: true}
			mouse := Buttons{RightMouse: true, portraitModifiers: true}
			step(Buttons{})
			step(full)
			if c.Store.State().Revision != before.Revision || c.Screen != ScreenBriefing {
				t.Fatal("briefing changed the portrait")
			}
			step(Buttons{})
			if err = c.openOutfit(); err != nil {
				t.Fatal(err)
			}
			if mode == gamestate.MissionFlight {
				step(full)
				step(Buttons{})
				if c.Store.State().Revision != before.Revision || c.Screen != ScreenOutfit {
					t.Fatal("Outfit Summary accepted the gesture")
				}
				for slot := 1; slot < len(s.Flight); slot++ {
					if err = c.openOrdnance(slot); err != nil {
						t.Fatal(err)
					}
					frame := c.Frame(false)
					step(full)
					step(Buttons{})
					if c.Store.State().Revision != before.Revision || !bytes.Equal(frame, c.Frame(false)) {
						t.Fatal("wingman was affected", slot)
					}
				}
				if err = c.openOrdnance(0); err != nil {
					t.Fatal(err)
				}
			}
			v := s.Ordnance
			step(Buttons{})
			menu, work := v.stack[0], v.Working
			assertClean := func() {
				t.Helper()
				if c.Store.State().Revision != before.Revision || s.playerPortrait != 0 {
					t.Fatal("non-activating input changed the portrait")
				}
			}
			step(Buttons{Backspace: true})
			assertClean()
			step(full) // Modifiers added after an already held Selector #2.
			assertClean()
			step(Buttons{})
			step(Buttons{AltQ: true})
			if c.Screen != ScreenQuit {
				t.Fatal(c.Screen)
			}
			step(mouse)
			assertClean()
			if c.Screen != ScreenOrdnance {
				t.Fatal("quit did not retain existing Selector #2 behaviour")
			}
			step(Buttons{})
			if _, err := v.Activate(ordnanceChoice(t, v, "aircraft", 0)); err != nil {
				t.Fatal(err)
			}
			step(full)
			assertClean()
			step(Buttons{})
			if _, err := v.Activate(len(v.Choices) - 1); err != nil {
				t.Fatal(err)
			}
			// Nested-menu handling above is independent of the gesture.
			v.stack[0] = menu
			v.restoreRowSelection()
			step(Buttons{})
			place, hover := v.rowPointer, v.Hover
			original := c.Frame(false)
			previous := 0
			// Two fresh Backspace presses, then the existing right mouse
			// and controller Selector #2 paths.
			for i, b := range []Buttons{full, full, mouse, {portraitModifiers: true}} {
				if i == 3 {
					device.s.States[9].Buttons[1] = true
				}
				step(b)
				if s.playerPortrait == previous || c.Store.State().Revision != before.Revision+uint64(i+1) {
					t.Fatal("fresh Selector #2 did not change portrait exactly once")
				}
				previous = s.playerPortrait
				for range 3 {
					step(b)
				}
				if s.playerPortrait != previous || c.Store.State().Revision != before.Revision+uint64(i+1) {
					t.Fatal("held Selector #2 repeated")
				}
				device.s.States[9].Buttons[1] = false
				step(Buttons{portraitModifiers: true})
			}
			if previous == 0 {
				step(full)
				previous = s.playerPortrait
			}
			if v.rowPointer != place || v.Hover != hover || v.stack[0] != menu || v.Working != work {
				t.Fatal("portrait changed cursor, menu selection or provisional equipment")
			}
			want := c.Frame(false)
			expected := append([]byte(nil), original...)
			rect := [4]int{previous / 6 * 48, previous % 6 * 32, 48, 32}
			if err := assetdata.OfficeBlit(v.Assets.Images["PILOT.PIC"], expected, rect, 3, 132, false); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, expected) || bytes.Equal(original, expected) {
				t.Fatal("armaments did not update only the expected atlas cell")
			}
			after := c.Store.State()
			committed := after.SelectedPilot()
			if committed.CareerPortrait != previous || committed.SavesPerMission() != wantSaves {
				t.Fatal("store or save allowance differs")
			}
			committed.CareerPortrait = 0
			if !reflect.DeepEqual(committed, before.SelectedPilot()) {
				t.Fatal("portrait changed unrelated pilot data")
			}

			reopened, err := gamestate.OpenSaveStore(c.Store.Directory, "")
			if err != nil {
				t.Fatal(err)
			}
			newPilot := reopened.State().SelectedPilot()
			if newPilot.CareerPortrait != previous {
				t.Fatal("reopened store lost portrait")
			}
			reprepared, err := prepareMissionSession(c.Office.Assets.Missions, newPilot, *c.MissionSeed, nil, nil, c.safeGameplayProfile(), c.r6Profile())
			if err != nil {
				t.Fatal(err)
			}
			afterFinal, err := finalPreflight(reprepared)
			if err != nil || filmHash(afterFinal) != launch || reprepared.playerPortrait != previous {
				t.Fatal("reprepared mission or launch changed beyond presentation", err)
			}

			// Navigate out via ACCEPT and use the ordinary briefing launch and
			// result transaction, with no pending result created by the portrait.
			if err := c.Handle(Actions{MenuEnd: true}); err != nil {
				t.Fatal(err)
			}
			act(t, c, Actions{Selector1: true})
			if mode == gamestate.MissionFlight {
				if c.Screen != ScreenOutfit {
					t.Fatal(c.Screen)
				}
				if bytes.Equal(s.Outfit.frame(0), c.Frame(false)) {
					t.Fatal("Outfit Summary still renders the default")
				}
				missionClick(t, c, 6)
			}
			if c.Screen != ScreenBriefing {
				t.Fatal(c.Screen)
			}
			if mode == gamestate.MissionSingle {
				startRendering(t, c)
				jFinishFade(t, c)
				if c.Mission.remainingSaves != wantSaves || c.Mission.ResultLaunch == nil {
					t.Fatal("portrait prevented normal result ownership or changed the save budget")
				}
				endFilm(t, c)
				verifyFilm(t, c)
				loopAcknowledge(t, c)
				reopened, err = gamestate.OpenSaveStore(c.Store.Directory, "")
				if err != nil || reopened.State().SelectedPilot().CareerPortrait != previous {
					t.Fatal("ordinary debrief commit lost the portrait", err)
				}
			}
			t.Logf("%s kept flight launch %s with persisted portrait %d", mode, launch, previous)
		})
	}
}

func TestPilotPortraitFailedCommitKeepsPrevious(t *testing.T) {
	c := authoredUIController(t)
	st := c.Store.State()
	p := st.SelectedPilot()
	p.MissionType, p.CareerPortrait = gamestate.MissionSingle, 20
	if err := c.Store.Commit(st); err != nil {
		t.Fatal(err)
	}
	if err := c.RefreshOffice(); err != nil {
		t.Fatal(err)
	}
	readyMission(t, c)
	if err := c.openOutfit(); err != nil {
		t.Fatal(err)
	}
	prepared := c.Mission
	concurrent, err := gamestate.OpenSaveStore(c.Store.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	external := concurrent.State()
	external.SelectedPilot().Name = "External edit"
	if err := concurrent.Commit(external); err != nil {
		t.Fatal(err)
	}
	var input inputLatch
	if err := c.Handle(input.Read(Buttons{RightMouse: true, portraitModifiers: true})); err == nil {
		t.Fatal("portrait edit overwrote concurrent changes")
	}
	saved, err := gamestate.OpenSaveStore(c.Store.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.missionSaveError == nil || prepared.playerPortrait != 20 ||
		!reflect.DeepEqual(saved.State(), concurrent.State()) {
		t.Fatal("failed portrait write published uncommitted state")
	}
}

func TestPilotPortraitPaletteCells(t *testing.T) {
	c := authoredUIController(t)
	a := c.Office.Assets.Missions
	atlas := a.Images["PILOT.PIC"]
	if len(atlas) != 64000 {
		t.Fatal("missing prepared PILOT.PIC")
	}
	cells := make(map[string]bool)
	for i := 0; i < 34; i++ {
		frame := make([]byte, 64000)
		rect := [4]int{i / 6 * 48, i % 6 * 32, 48, 32}
		if err := assetdata.OfficeBlit(atlas, frame, rect, 0, 0, false); err != nil {
			t.Fatal(err)
		}
		id := assetdata.Hash(frame)
		if cells[id] || bytes.Count(frame, []byte{0}) == len(frame) {
			t.Fatalf("pilot portrait %d is duplicate or empty", i)
		}
		cells[id] = true
	}
}
