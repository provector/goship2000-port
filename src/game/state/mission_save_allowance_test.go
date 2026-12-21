package state

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	assetdata "gunship2000-assets/game/assets"
)

func TestCareerSaveLegacyWings(t *testing.T) {
	zero, seven := uint64(0), uint64(7)
	for _, tt := range []struct {
		name   string
		rank   Rank
		wings  byte
		stored *uint64
		want   uint64
	}{
		{"WOC", RankWOC, 0x1f, nil, 0},
		{"ordinary with old Master wings", RankWO1, 0x1d, nil, 1},
		{"Senior with old ordinary wings", RankCaptain, 0x16, nil, 2},
		{"Master with old ordinary wings", RankCaptain, 0x17, nil, 3},
		{"higher rank without wings", RankColonel, 0x1c, nil, 1},
		{"explicit zero", RankColonel, 0x1f, &zero, 0},
		{"explicit seven", RankColonel, 0x1f, &seven, 7},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := saveTestPilot(t, tt.name)
			p.Rank, p.LegacyRaw[0x55], p.MissionSaveAllowance = tt.rank, tt.wings, tt.stored
			p.Statistics.MissionCampaignCounter = 725
			if got := p.SavesPerMission(); got != tt.want {
				t.Fatalf("got %d saves, want %d", got, tt.want)
			}
		})
	}
}

func TestCareerSaveLegacyDefaultsAndSlotIsolation(t *testing.T) {
	s := saveTestStore(t)
	first := saveTestPilot(t, "New WOC")
	second := saveTestPilot(t, "Veteran")
	second.Rank, second.Statistics.MissionCampaignCounter = RankColonel, 725
	if first.SavesPerMission() != 0 || second.SavesPerMission() != 1 {
		t.Fatal("rank-based legacy default")
	}
	state := s.State()
	senior, master := saveTestPilot(t, "Senior"), saveTestPilot(t, "Master")
	senior.Rank, senior.LegacyRaw[0x55] = RankCaptain, 0x16
	master.Rank, master.LegacyRaw[0x55] = RankCaptain, 0x17
	state.Slots[0], state.Slots[1], state.Slots[2], state.Slots[3] = first, second, senior, master
	state.SelectedPilotID = first.ID
	if err := s.Commit(state); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSaveStore(s.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	state = s.State()
	if state.Slots[0].SavesPerMission() != 0 || state.Slots[1].SavesPerMission() != 1 {
		t.Fatal("reopened legacy defaults")
	}
	for i := 2; i < 4; i++ {
		if p := state.Slots[i]; p.MissionSaveAllowance != nil || p.SavesPerMission() != uint64(i) {
			t.Fatalf("slot %d lost its legacy wings on reopen", i)
		}
	}
	zero, six := uint64(0), uint64(6)
	state.Slots[0].Rank, state.Slots[0].MissionSaveAllowance = RankCaptain, &zero
	state.Slots[1].MissionSaveAllowance = &six
	if err := s.Commit(state); err != nil {
		t.Fatal(err)
	}
	state = s.State()
	if state.Slots[0].SavesPerMission() != 0 || state.Slots[1].SavesPerMission() != 6 {
		t.Fatal("explicit allowances crossed slots")
	}
	state.Slots[1] = saveTestPilot(t, "Replacement")
	state.SelectedPilotID = state.Slots[1].ID
	if err := s.Commit(state); err != nil || s.State().SelectedPilot().SavesPerMission() != 0 {
		t.Fatal("replacement inherited allowance", err)
	}
}

func TestCareerSaveFirstPromotionCommitsOnce(t *testing.T) {
	s := saveTestStore(t)
	state := commitTestPilot(t, s, "Training")
	if state.SelectedPilot().SavesPerMission() != 0 {
		t.Fatal("new recruit")
	}
	promote := func() string {
		start, err := s.BeginSortie(pendingTestStart())
		if err != nil {
			t.Fatal(err)
		}
		facts := SortieFacts{SortieID: start.ID, SourceProfile: start.SourceProfile, MissionType: MissionTraining,
			ActorCount: 1, Reason: "base", SourceFlags: 0x81, Coefficient: 10, ElapsedDA: 128,
			RawScore: 300, LaunchSwitches: 0x400, InactiveHeaderPolicy: SortieFreshInactiveHeaders,
			ObjectCount: 80, Targets: make([][62]byte, 5), RecommendedSelectors: []byte{0}, AcceptedSelectors: []byte{0},
			SelectorMultisetMatch: true, LaunchObjectiveKinds: [2]int16{3, 3}}
		proposal, err := ProposeSortie(start.PilotBefore, facts, pendingTestTables())
		if err != nil || proposal.AcceptedPilot.Rank != RankWO1 {
			t.Fatal("fixture did not qualify for WO1", err)
		}
		if err = s.StageSortieResult(start.ID, proposal); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err = s.CommitSortie(start.ID); err != nil {
				t.Fatal(err)
			}
		}
		s, err = OpenSaveStore(s.Directory, "")
		if err != nil || s.State().SelectedPilot().SavesPerMission() != 1 {
			t.Fatal("promotion reward did not survive restart", err)
		}
		return start.ID
	}
	first := promote()
	s = restoreAllowanceBackup(t, s, false)
	if p := s.State().SelectedPilot(); p.Rank != RankWOC || p.SavesPerMission() != 0 {
		t.Fatalf("restored %v with %d saves", p.Rank, p.SavesPerMission())
	}
	if second := promote(); first == second {
		t.Fatal("reused sortie identity")
	} else {
		t.Logf("promotion %s -> Phoenix -> promotion %s", first, second)
	}

}

func TestCareerSaveRepeatedCommissionCommits(t *testing.T) {
	s := saveTestStore(t)
	st := commitTestPilot(t, s, "Career")
	p := st.SelectedPilot()
	p.Rank, p.MissionType, p.Statistics.CareerScore = RankWO1, MissionSingle, 2800
	p.CareerPortrait = 22
	p.LegacyRaw[0x54] = byte(p.Rank.Raw())
	binary.LittleEndian.PutUint32(p.LegacyRaw[0x72:], uint32(p.Statistics.CareerScore))
	if err := s.Commit(st); err != nil {
		t.Fatal(err)
	}
	previousOffer := 0
	for i, accept := range []bool{false, false, true} {
		start, err := s.BeginSortie(pendingTestStart())
		if err != nil {
			t.Fatal(err)
		}
		facts := pendingTestProposal(t, s, start).Facts
		facts.RawScore, facts.SourceFlags, facts.Coefficient = 350, 0x81, 10
		if accept {
			facts.RawScore = 3200
		}
		proposal, err := ProposeSortie(start.PilotBefore, facts, pendingTestTables())
		if err != nil || !proposal.Commission || proposal.CommanderRank < previousOffer {
			t.Fatal("commission offer or escalation", err)
		}
		if i == 1 && proposal.CommanderRank <= previousOffer {
			t.Fatal("second offer did not rise to a higher rank")
		}
		previousOffer = proposal.CommanderRank
		if err := s.StageSortieResult(start.ID, proposal); err != nil {
			t.Fatal(err)
		}
		if got := s.State().SelectedPilot().SavesPerMission(); got != uint64(1+i) {
			t.Fatal("offer granted an unconfirmed reward", got)
		}
		if err := s.SetSortieCommission(start.ID, accept); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := s.CommitSortie(start.ID); err != nil {
				t.Fatal(err)
			}
		}
		s, err = OpenSaveStore(s.Directory, "")
		if err != nil {
			t.Fatal(err)
		}
		got := s.State().SelectedPilot()
		want, err := ResolveSortieProposal(proposal, accept)
		if err != nil || got.Rank != want.Rank {
			t.Fatal("commission result changed", err)
		}
		if got.SavesPerMission() != uint64(min(3, 2+i)) {
			t.Fatal("reward or duplicate commit", got.SavesPerMission())
		}
		if got.CareerPortrait != p.CareerPortrait {
			t.Fatal("commission decision lost the career portrait")
		}
		got.MissionSaveAllowance = want.MissionSaveAllowance
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		if string(a) != string(b) {
			t.Fatal("career result differs beyond allowance")
		}
		t.Logf("offer=%d accepted=%t rank=%s saves=%d", previousOffer, accept, got.Rank, min(3, 2+i))
	}
}

func TestCareerSaveCampaignUsesPreResultWings(t *testing.T) {
	seven := uint64(7)
	for _, tt := range []struct {
		name   string
		wings  byte
		stored *uint64
		want   uint64
	}{
		{"ordinary to Senior", 1, nil, 2},
		{"Senior to Master", 2, nil, 3},
		{"Master wins again", 3, nil, 4},
		{"explicit Master wins again", 3, &seven, 8},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := nResultPilot(RankCaptain)
			p.MissionType, p.LegacyRaw[0x55], p.MissionSaveAllowance = MissionCampaign, tt.wings, tt.stored
			p.CareerPortrait = 27
			f := contextFacts()
			f.MissionType, f.SourceFlags = MissionCampaign, 0x83
			f.LaunchSwitches |= 0x8000
			in := campaignInput(t)
			in.LaunchDraft.ResultCounters = [2]int{4, 0}
			p.Campaign = in.LaunchDraft
			f.ResultContext.Campaign = &in
			if err := FinalizeSortieFacts(&f); err != nil {
				t.Fatal(err)
			}
			proposal, err := ProposeSortie(p, f, nResultTables())
			if err != nil {
				t.Fatal(err)
			}
			if c := proposal.Result.Campaign; c == nil || !c.Concluded || c.Verdict <= 0 || proposal.Commission {
				t.Fatalf("expected campaign victory without commission offer, got %+v and %v", c, proposal.Commission)
			}
			pilot, err := ResolveSortieProposal(proposal, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := pilot.LegacyRaw[0x55] & 3; got != min(tt.wings+1, 3) {
				t.Fatalf("result wings = %d", got)
			}
			if pilot.CareerPortrait != p.CareerPortrait {
				t.Fatal("campaign victory lost the career portrait")
			}
			doc := &sortieDocument{PendingSortie: PendingSortie{Proposal: proposal}}
			applyCareerSaveRewards(doc, pilot, true)
			if got := pilot.SavesPerMission(); got != tt.want {
				t.Fatalf("got %d saves, want %d", got, tt.want)
			}
		})
	}
}

func TestCareerSaveHistoricalWingsCommitRecovery(t *testing.T) {
	s := saveTestStore(t)
	st := commitTestPilot(t, s, "Earlier Senior")
	p := st.SelectedPilot()
	p.Rank, p.MissionType, p.Statistics.CareerScore = RankWO1, MissionSingle, 2800
	p.LegacyRaw[0x54], p.LegacyRaw[0x55] = byte(p.Rank.Raw()), 0x0a
	binary.LittleEndian.PutUint32(p.LegacyRaw[0x72:], uint32(p.Statistics.CareerScore))
	if err := s.Commit(st); err != nil {
		t.Fatal(err)
	}
	start, err := s.BeginSortie(pendingTestStart())
	if err != nil {
		t.Fatal(err)
	}
	facts := pendingTestProposal(t, s, start).Facts
	facts.RawScore, facts.SourceFlags, facts.Coefficient = 350, 0x81, 10
	proposal, err := ProposeSortie(start.PilotBefore, facts, pendingTestTables())
	if err != nil || !proposal.Commission {
		t.Fatal("fixture did not produce a commission offer", err)
	}
	if err := s.StageSortieResult(start.ID, proposal); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSortieCommission(start.ID, false); err != nil {
		t.Fatal(err)
	}

	// Reproduce a packages02 journal interrupted after writing its pilot.
	// That version based the reward on one legacy save even with Senior wings.
	journal := pendingCommitJournal(t, s, start.ID)
	pilotOp, sortieOp := &journal.Operations[0], &journal.Operations[1]
	pilot, err := decodePilot(pilotOp.After, start.PilotID)
	if err != nil {
		t.Fatal(err)
	}
	oldAllowance := uint64(2)
	pilot.MissionSaveAllowance = &oldAllowance
	pilotOp.After, err = assetdata.JsonBytes(pilotDocument{pilotSchemaVersion, pilot})
	if err != nil {
		t.Fatal(err)
	}
	var doc sortieDocument
	if err := assetdata.DecodeObject(sortieOp.After, &doc); err != nil {
		t.Fatal(err)
	}
	doc.CareerSaveRewards, doc.CommittedPilot = true, assetdata.Hash(pilotOp.After)
	sortieOp.After, err = assetdata.JsonBytes(&doc)
	if err != nil {
		t.Fatal(err)
	}
	journalRaw, err := assetdata.JsonBytes(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Directory, saveJournal), journalRaw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Directory, pilotOp.Path), pilotOp.After, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := OpenSaveStore(s.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	revision := loaded.State().Revision
	if err := loaded.CommitSortie(start.ID); err != nil {
		t.Fatal(err)
	}
	got := loaded.State()
	if got.Revision != revision || got.SelectedPilot().SavesPerMission() != oldAllowance {
		t.Fatal("historical commission reward was changed or awarded again")
	}
	doc.CommittedPilot = assetdata.Hash([]byte("forged pilot"))
	if err := validateSortieDocument(&doc); err == nil {
		t.Fatal("an unrelated pilot digest passed historical validation")
	}
}

func TestCareerSaveRewardCombinations(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after Rank
		campaign      *CampaignResultProposal
		rejected      bool
		want          uint64
	}{
		{"training", RankWOC, RankWO1, nil, false, 1},
		{"ordinary-promotion", RankCaptain, RankMajor, nil, false, 1},
		{"victory", RankCaptain, RankCaptain, &CampaignResultProposal{Concluded: true, Verdict: 1}, false, 2},
		{"defeat", RankCaptain, RankCaptain, &CampaignResultProposal{Concluded: true, Verdict: -1}, false, 1},
		{"incomplete", RankCaptain, RankCaptain, &CampaignResultProposal{Verdict: 1}, false, 1},
		{"victory-and-refusal", RankWO1, RankWO1, &CampaignResultProposal{Concluded: true, Verdict: 1}, true, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := &Pilot{Rank: tc.before}, &Pilot{Rank: tc.after}
			doc := &sortieDocument{PendingSortie: PendingSortie{
				Proposal: &SortieProposal{PilotBefore: before, Result: &SortieResultDetails{Campaign: tc.campaign}, Commission: tc.rejected},
			}}
			if tc.rejected {
				declined := false
				doc.CommissionChoice = &declined
				before.LegacyRaw = make([]byte, LegacyRecordSize)
				before.LegacyRaw[0x55] = 2
				after.LegacyRaw = make([]byte, LegacyRecordSize)
				after.LegacyRaw[0x55] = 3
			}
			applyCareerSaveRewards(doc, after, true)
			if got := after.SavesPerMission(); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func restoreAllowanceBackup(t *testing.T, s *SaveStore, targeted bool) *SaveStore {
	t.Helper()
	id := s.State().SelectedPilot().ID
	snap, err := s.RecoveryCandidateForPilot(id)
	if err != nil || snap == nil {
		t.Fatal("missing Phoenix backup", err)
	}
	counter := snap.State.SelectedPilot().Statistics.PhoenixCounter
	if targeted {
		err = s.RestoreForPilot(id, snap.ID)
	} else {
		err = s.Restore(snap.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err = OpenSaveStore(s.Directory, "")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.State().SelectedPilot(); p.ID != id || p.Statistics.PhoenixCounter != counter-1 {
		t.Fatal("wrong recovery owner or Phoenix count")
	}
	if again, err := s.RecoveryCandidateForPilot(id); err != nil || again != nil {
		t.Fatal("backup not consumed", err)
	}
	return s
}

func TestPhoenixAllowance(t *testing.T) {
	zero, three, four, six := uint64(0), uint64(3), uint64(4), uint64(6)
	for _, tc := range []struct {
		name          string
		wings         byte
		stored        *uint64
		before, after uint64
	}{
		{"explicit zero", 3, &zero, 0, 1},
		{"Senior", 2, nil, 2, 3},
		{"Master", 3, nil, 3, 4},
		{"unchanged", 3, &six, 6, 6},
		{"explicit four", 1, &four, 4, 5},
		// Campaigns require commissioned leaders. Supply the combined result
		// here to test recovery without manufacturing an invalid sortie.
		{"two rewards", 3, &three, 3, 5},
	} {
		for _, api := range []string{"selected", "targeted"} {
			t.Run(tc.name+"/"+api, func(t *testing.T) {
				s := saveTestStore(t)
				st := commitTestPilot(t, s, "Phoenix")
				st.Slots[1] = saveTestPilot(t, "Other")
				st.Slots[1].MissionSaveAllowance = &six
				p := st.SelectedPilot()
				p.Rank = RankCaptain
				p.LegacyRaw[0x54], p.LegacyRaw[0x55] = byte(p.Rank.Raw()), tc.wings
				p.MissionSaveAllowance = tc.stored
				if err := s.Commit(st); err != nil {
					t.Fatal(err)
				}
				if err := s.PrepareMissionSnapshot(); err != nil {
					t.Fatal(err)
				}
				st = s.State()
				p = st.SelectedPilot()
				if tc.after-tc.before == 2 {
					declined := false
					proposal := &SortieProposal{PilotBefore: p, Commission: true, Result: &SortieResultDetails{Campaign: &CampaignResultProposal{Concluded: true, Verdict: 1}}}
					doc := &sortieDocument{PendingSortie: PendingSortie{Proposal: proposal, CommissionChoice: &declined}}
					applyCareerSaveRewards(doc, p, true)
					if p.SavesPerMission() != tc.after {
						t.Fatal("combined reward")
					}
				} else {
					p.MissionSaveAllowance = &tc.after
				}
				p.LegacyRaw[0x55] = 3
				p.CareerPortrait = 19
				if err := s.Commit(st); err != nil {
					t.Fatal(err)
				}
				s = restoreAllowanceBackup(t, s, api == "targeted")
				st = s.State()
				p = st.SelectedPilot()
				if p.CareerPortrait != 19 || st.Slots[1].SavesPerMission() != 6 {
					t.Fatal("portrait or peer changed")
				}
				if p.SavesPerMission() != tc.before || (p.MissionSaveAllowance == nil) != (tc.stored == nil) {
					t.Fatalf("restored %d want %d with original field presence", p.SavesPerMission(), tc.before)
				}
			})
		}
	}
}

func TestPhoenixAllowanceCommittedRewards(t *testing.T) {
	for _, tc := range []struct {
		name              string
		campaign, refusal bool
		want              uint64
	}{
		{"campaign", true, false, 4}, {"commission", false, true, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := saveTestStore(t)
			st := commitTestPilot(t, s, "Veteran")
			p := st.SelectedPilot()
			initial := tc.want - 1
			p.MissionSaveAllowance = &initial
			p.Rank, p.MissionType = RankCaptain, MissionSingle
			if tc.refusal {
				p.Rank = RankWO1
				p.Statistics.CareerScore = 2800
			}
			p.LegacyRaw[0x54], p.LegacyRaw[0x55] = byte(p.Rank.Raw()), 3
			binary.LittleEndian.PutUint32(p.LegacyRaw[0x72:], uint32(p.Statistics.CareerScore))
			in := campaignInput(t)
			if tc.campaign {
				in.LaunchDraft.ResultCounters = [2]int{4, 0}
				p.MissionType, p.Campaign = MissionCampaign, in.LaunchDraft
			}
			if err := s.Commit(st); err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				start, err := s.BeginSortie(pendingTestStart())
				if err != nil {
					t.Fatal(err)
				}
				f := contextFacts()
				f.SortieID, f.SourceFlags = start.ID, 0x83
				if tc.campaign {
					f.MissionType = MissionCampaign
					f.LaunchSwitches |= 0x8000
					f.ResultContext.Campaign = &in
					if err := FinalizeSortieFacts(&f); err != nil {
						t.Fatal(err)
					}
				} else {
					f = pendingTestProposal(t, s, start).Facts
					f.RawScore, f.SourceFlags, f.Coefficient = 350, 0x81, 10
				}
				proposal, err := ProposeSortie(start.PilotBefore, f, nResultTables())
				if err != nil {
					t.Fatal(err)
				}
				if proposal.Commission != tc.refusal {
					t.Fatalf("unexpected commission %v score %d", proposal.Commission, proposal.AcceptedPilot.Statistics.CareerScore)
				}
				if tc.campaign {
					if r := proposal.Result.Campaign; r == nil || !r.Concluded || r.Verdict <= 0 {
						t.Fatal("missing campaign win")
					}
				}
				if err := s.StageSortieResult(start.ID, proposal); err != nil {
					t.Fatal(err)
				}
				if tc.refusal {
					if err := s.SetSortieCommission(start.ID, false); err != nil {
						t.Fatal(err)
					}
				}
				for range 2 {
					if err := s.CommitSortie(start.ID); err != nil {
						t.Fatal(err)
					}
				}
				if got := s.State().SelectedPilot().SavesPerMission(); got != tc.want {
					t.Fatalf("committed %d want %d", got, tc.want)
				}
				t.Logf("sortie %s saves %d", start.ID, tc.want)
				if i == 0 {
					s = restoreAllowanceBackup(t, s, true)
					if got := s.State().SelectedPilot().SavesPerMission(); got != initial {
						t.Fatalf("restored %d want %d", got, initial)
					}
				}
			}
		})
	}
}
