package menus

import (
	"encoding/binary"
	"testing"
	"time"

	gamestate "gunship2000-assets/game/state"
)

func TestMissionSaveBudgetSurvivesReplacementAndLoads(t *testing.T) {
	c := authoredUIController(t)
	s := c.Store.State()
	p := s.SelectedPilot()
	count := uint64(3)
	p.MissionSaveAllowance, p.MissionType = &count, gamestate.MissionSingle
	if err := c.Store.Commit(s); err != nil {
		t.Fatal(err)
	}
	if err := c.RefreshOffice(); err != nil {
		t.Fatal(err)
	}
	c.simulationProfile = ""
	launch := func() {
		t.Helper()
		readyMission(t, c)
		startRendering(t, c)
		jFinishFade(t, c)
		if c.Mission.remainingSaves != 3 || c.Rendering.sessionPoint != nil {
			t.Fatal("fresh mission budget or snapshot")
		}
	}
	launch()
	var prior *missionPoint
	for i, want := range []uint64{2, 1, 0} {
		live := c.Rendering
		if i == 1 {
			targets := live.ResultTargets
			live.ResultTargets = nil
			if err := c.savePoint(); err == nil || live.sessionPoint != prior || c.Mission.remainingSaves != 2 {
				t.Fatal("failed replacement spent a save or removed the previous point")
			}
			live.ResultTargets = targets
		}
		if err := c.savePoint(); err != nil || c.Mission.remainingSaves != want || c.Rendering.sessionPoint == prior {
			t.Fatal("replacement", want, err)
		}
		prior = c.Rendering.sessionPoint
		if want == 0 {
			if err := c.savePoint(); err == nil || c.Rendering.sessionPoint != prior {
				t.Fatal("zero allowance damaged valid snapshot")
			}
		}
		if err := c.AdvanceRendering(.22); err != nil {
			t.Fatal(err)
		}
		if want < 2 {
			if err := c.loadPoint(); err != nil || c.Mission.remainingSaves != want || compareFilmCheckpoint(prior.checkpoint, c.Rendering.FilmCheckpoint()) != "" {
				t.Fatal("load restored another state or replenished saves", err)
			}
		}
		t.Logf("save %d remaining=%d checkpoint=%d", i+1, want, prior.recorder.Ordinal)
	}
	act(t, c, Actions{GPSOpen: true})
	act(t, c, Actions{Cancel: true})
	act(t, c, Actions{})
	if c.Mission.remainingSaves != 0 || c.Rendering.sessionPoint != prior {
		t.Fatal("GPS reset the budget or point")
	}
	endFilm(t, c)
	verifyFilm(t, c)
	loopAcknowledge(t, c)
	if c.Store.State().SelectedPilot().SavesPerMission() != 3 {
		t.Fatal("mission spending changed career allowance")
	}
	launch()
}

func missionSaveCrashFixture(t *testing.T) *FrontEnd {
	t.Helper()
	c := authoredUIController(t)
	c.simulationProfile = ""
	state := c.Store.State()
	state.SelectedPilot().MissionType = gamestate.MissionSingle
	if err := c.Store.Commit(state); err != nil {
		t.Fatal(err)
	}
	if err := c.RefreshOffice(); err != nil {
		t.Fatal(err)
	}
	readyMission(t, c)
	c.Mission.Settings.Landings = 1
	startRendering(t, c)
	jFinishFade(t, c)
	p := c.Rendering
	base := p.ResultTargets.Records[0]
	approach := &FilmApproach{H0: binary.LittleEndian.Uint32(base[42:]), H1: binary.LittleEndian.Uint32(base[46:]), Angles: [3]uint16{0, 0, 0x2000}, AboveSupport: 3, Rotor: 1, Stage: 128, Vertical: -28}
	if err := c.ApplyFilmInitialAdjustment(FilmInitialAdjustment{Label: "W6.7 rough-contact approach", Approach: approach}); err != nil {
		t.Fatal(err)
	}
	p.Flight.RequireTerminalAck = true
	return c
}

func reachMissionSaveCrash(t *testing.T, c *FrontEnd) {
	t.Helper()
	act(t, c, Actions{Cancel: true})
	act(t, c, Actions{})
	for i := 0; i < 50 && c.Screen != ScreenCrash; i++ {
		if err := c.AdvanceRendering(.12); err != nil {
			t.Fatal(err)
		}
		c.beginCrashPresentation(false)
		if _, err := c.RenderRGBA(false); err != nil {
			t.Fatal(err)
		}
		c.MarkScenePresented()
	}
	if c.Screen != ScreenCrash || !c.crashLoadWindow() {
		t.Fatal("rough-contact presentation missing", c.Screen)
	}
}

func TestMissionSaveCrashLastChance(t *testing.T) {
	for _, tc := range []struct {
		name          string
		at            time.Duration
		save, recover bool
	}{
		{"early", 100 * time.Millisecond, true, true},
		{"near-deadline", 3499 * time.Millisecond, true, true},
		{"cancel", 2990 * time.Millisecond, true, false},
		{"empty", 200 * time.Millisecond, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := missionSaveCrashFixture(t)
			if tc.save {
				c.Mission.remainingSaves = 1
				if err := c.savePoint(); err != nil {
					t.Fatal(err)
				}
			} else {
				c.Mission.remainingSaves = 0
			}
			mark := c.Rendering.sessionPoint
			reachMissionSaveCrash(t, c)
			if !c.crashLoadWindow() || c.Screen != ScreenCrash || c.pointDialogAvailable(saveMissionPoint) || !c.pointDialogAvailable(loadMissionPoint) || c.canLoadPoint() != tc.save {
				t.Fatal("wrong crash dialog eligibility", c.Screen)
			}
			if err := c.savePoint(); err == nil || c.Rendering.sessionPoint != mark {
				t.Fatal("crash save replaced the point")
			}
			if !tc.save && c.pointDialogLines(true)[0] != "No saved mission available." {
				t.Fatal("unexpected empty message")
			}
			q := c.crash
			if err := c.advanceCrashClock(tc.at.Seconds()); err != nil || q.elapsed != tc.at {
				t.Fatal(q.elapsed, err)
			}
			if tc.save {
				pending, err := c.Store.PendingSortie()
				if err != nil || pending == nil || pending.Phase != gamestate.SortieActive || pending.Proposal != nil {
					t.Fatal("crash result staged while recoverable", err)
				}
			}
			clock := flightWindowClock{}
			for range 2 {
				_, seconds := clock.frame(5, true)
				if err := c.advanceCrashClock(seconds); err != nil || q.elapsed != tc.at {
					t.Fatal("modal advanced crash")
				}
				_, seconds = clock.frame(5, false)
				if err := c.advanceCrashClock(seconds); err != nil || q.elapsed != tc.at {
					t.Fatal("dismissal counted wall time")
				}
			}
			t.Logf("crash held at %v through two modal cancellations, duration %v", q.elapsed, q.duration())
			if tc.recover {
				if err := c.loadPoint(); err != nil || c.crash != nil || c.Screen != ScreenScene || c.Rendering.Flight.State.Terminal != nil || c.Mission.remainingSaves != 0 {
					t.Fatal("restoration retained crash or changed budget", err)
				}
				if err := c.advanceCrashClock(20); err != nil || c.Screen != ScreenScene {
					t.Fatal("abandoned crash terminated the restored mission", err)
				}
				// The witness point is an unsafe approach. A controlled voluntary
				// ending confirms the recovered branch publishes once.
				endFilm(t, c)
				id := c.Debrief.Pending.Start.ID
				verifyFilm(t, c)
				loopAcknowledge(t, c)
				revision := c.Store.State().Revision
				if err := c.Store.CommitSortie(id); err != nil || c.Store.State().Revision != revision {
					t.Fatal("duplicate result after recovery", err)
				}
			} else {
				if err := c.advanceCrashClock((q.duration() - tc.at).Seconds()); err != nil || c.Screen != ScreenDebrief || c.pointDialogAvailable(loadMissionPoint) {
					t.Fatal("wrong crash deadline or post-crash load", c.Screen, err)
				}
			}
		})
	}
}
