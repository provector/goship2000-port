package state

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	assetdata "gunship2000-assets/game/assets"
)

func TestPilotPortraitAlternatives(t *testing.T) {
	p := saveTestPilot(t, "Default")
	raw, err := json.Marshal(p)
	if err != nil || bytes.Contains(raw, []byte(`"career_portrait"`)) {
		t.Fatal("default changed the historic pilot document", err)
	}
	if err := json.Unmarshal(raw, p); err != nil || p.CareerPortrait != 0 {
		t.Fatal("legacy pilot did not default to portrait zero", err)
	}
	// Two stored wingmen and two blank slots in the original roster layout.
	for i, portrait := range []byte{1, 33} {
		start := 0x55 + 41*(i+1)
		p.LegacyRaw[start] = byte('A' + i)
		p.LegacyRaw[start+36] = portrait
	}
	p.CareerPortrait = 7
	choices := p.PortraitAlternatives()
	if len(choices) != 31 || choices[0] != 0 {
		t.Fatalf("default was not eligible or wrong squadron exclusions: %v", choices)
	}
	var want []int
	for i := 0; i < 34; i++ {
		if i != 1 && i != 7 && i != 33 {
			want = append(want, i)
		}
	}
	if !reflect.DeepEqual(choices, want) {
		t.Fatalf("portrait pool %v, want %v", choices, want)
	}
	for i := 0; i < 34; i++ {
		full := [4]int{i / 6 * 48, i % 6 * 32, 48, 32}
		outfit := [4]int{full[0] + 5, full[1], 37, 32}
		if !assetdata.OfficeRectFits(full) || !assetdata.OfficeRectFits(outfit) {
			t.Fatalf("portrait %d outside PILOT.PIC", i)
		}
	}
	all := make([]SquadronPilot, 33)
	for i := range all {
		all[i] = SquadronPilot{Name: "Occupied", Portrait: i + 1}
	}
	if got := pilotPortraitAlternatives(0, all); len(got) != 0 {
		t.Fatalf("exhausted pool offered %v", got)
	}
}

func TestPilotPortraitPersistenceAndPhoenix(t *testing.T) {
	for _, targeted := range []bool{false, true} {
		name := "selected"
		if targeted {
			name = "targeted"
		}
		t.Run(name, func(t *testing.T) {
			s := saveTestStore(t)
			st := commitTestPilot(t, s, "Player")
			st.Slots[0].CareerPortrait = 17
			st.Slots[1] = saveTestPilot(t, "Other")
			seven := uint64(7)
			st.Slots[0].MissionSaveAllowance = &seven
			if err := s.Commit(st); err != nil {
				t.Fatal(err)
			}
			if err := s.PrepareMissionSnapshot(); err != nil {
				t.Fatal(err)
			}

			// Returning to the original portrait is a deliberate selection,
			// and recovery must retain it even when the backup selected another.
			st = s.State()
			st.Slots[0].CareerPortrait = 0
			if err := s.Commit(st); err != nil {
				t.Fatal(err)
			}
			loaded, err := OpenSaveStore(s.Directory, "")
			if err != nil {
				t.Fatal(err)
			}
			id := st.Slots[0].ID
			snapshot, err := loaded.RecoveryCandidateForPilot(id)
			if err != nil || snapshot == nil || snapshot.State.SelectedPilot().CareerPortrait != 17 {
				t.Fatal("backup lost earlier portrait", err)
			}
			if targeted {
				err = loaded.RestoreForPilot(id, snapshot.ID)
			} else {
				err = loaded.Restore(snapshot.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			state := loaded.State()
			if p := state.SelectedPilot(); p.CareerPortrait != 0 || p.SavesPerMission() != 7 {
				t.Fatal("Phoenix undid the current career preference or save allowance")
			}
			state.Slots[0].CareerPortrait = 23
			state.SelectedPilotID = state.Slots[1].ID
			if err := loaded.Commit(state); err != nil {
				t.Fatal(err)
			}
			loaded, err = OpenSaveStore(s.Directory, "")
			if err != nil {
				t.Fatal(err)
			}
			state = loaded.State()
			if state.Slots[0].CareerPortrait != 23 || state.SelectedPilot().CareerPortrait != 0 {
				t.Fatal("portrait did not persist independently of selection")
			}
			state.Slots[0] = saveTestPilot(t, "Replacement")
			state.SelectedPilotID = state.Slots[0].ID
			if err := loaded.Commit(state); err != nil || loaded.State().SelectedPilot().CareerPortrait != 0 {
				t.Fatal("replacement inherited portrait", err)
			}
		})
	}
}
