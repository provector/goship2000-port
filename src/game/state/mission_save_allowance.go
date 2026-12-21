package state

import "math"

// SavesPerMission supplies the legacy default without changing historical pilot
// documents or the hashes of recorded career transactions.
func (p *Pilot) SavesPerMission() uint64 {
	return p.savesPerMission(true)
}

func (p *Pilot) savesPerMission(useWings bool) uint64 {
	if p.MissionSaveAllowance != nil {
		return *p.MissionSaveAllowance
	}
	if p.Rank.Raw() <= RankWOC.Raw() {
		return 0
	}
	if useWings && len(p.LegacyRaw) > 0x55 {
		// The low two bits are current wings. Bits 2–3 hold previous wings.
		return max(1, uint64(p.LegacyRaw[0x55]&3))
	}
	return 1
}

// Apply the rewards only to the materialized career result at final ack, or
// when checking that committed document's digest. Scoring and debrief recalc
// use the original proposal and never accumulate rewards.
func applyCareerSaveRewards(doc *sortieDocument, pilot *Pilot, useWings bool) bool {
	proposal := doc.Proposal
	before := proposal.PilotBefore
	count := before.savesPerMission(useWings)
	var rewards uint64
	if before.Rank == RankWOC && pilot.Rank == RankWO1 {
		rewards++
	}
	if proposal.Commission && doc.CommissionChoice != nil && !*doc.CommissionChoice {
		rewards++
	}
	if proposal.Result != nil {
		if campaign := proposal.Result.Campaign; campaign != nil && campaign.Concluded && campaign.Verdict > 0 {
			rewards++
		}
	}
	// Retain the pre-result allowance if the legacy default changed implicitly.
	if rewards == 0 && count == pilot.savesPerMission(useWings) {
		return false
	}
	count += min(rewards, math.MaxUint64-count)
	pilot.MissionSaveAllowance = &count
	return true
}
