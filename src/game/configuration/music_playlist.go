package configuration

import "encoding/json"

// Original GS4 events in dispatcher order. The stable IDs also name saved preferences.
type MusicEvent struct {
	Event           uint16
	ID, Label, Help string
	Song            int
}

var MusicEvents = [...]MusicEvent{
	{0x19, "promotion_a", "Promotion recommendation A", "Successful mission with rank recommendation A.", 8},
	{0x1a, "promotion_b", "Promotion recommendation B", "Successful mission with rank recommendation B.", 7},
	{0x1b, "mission_success", "Successful mission", "Played at a successful mission debriefing.", 6},
	{0x1c, "mission_failure", "Unsuccessful mission", "Played at an unsuccessful mission debriefing.", 5},
	{0x1d, "office", "Office", "Office introduction and repeating background.", 0},
	{0x1e, "campaign_success", "Positive Campaign outcome", "Played at a positive Campaign outcome.", 3},
	{0x1f, "campaign_failure", "Negative Campaign outcome", "Played at a negative Campaign outcome.", 4},
	{0x20, "special_loss", "Special loss", "Played at the special loss debriefing.", 2},
}

const OfficeMusic = 0x1d

func FindMusicEvent(event uint16) (MusicEvent, bool) {
	if event < 0x19 || event > 0x20 {
		return MusicEvent{}, false
	}
	return MusicEvents[event-0x19], true
}

type MusicPlaylist [len(MusicEvents)]AudioEdition

func (p MusicPlaylist) MarshalJSON() ([]byte, error) {
	if p == (MusicPlaylist{}) {
		return []byte("null"), nil
	}
	entries := make(map[string]AudioEdition)
	for i, event := range MusicEvents {
		if p[i] != "" {
			entries[event.ID] = p[i]
		}
	}
	return json.Marshal(entries)
}
func (p *MusicPlaylist) UnmarshalJSON(b []byte) error {
	var entries map[string]AudioEdition
	*p = MusicPlaylist{}
	if json.Unmarshal(b, &entries) == nil {
		for i, event := range MusicEvents {
			p[i] = entries[event.ID]
		}
	}
	return nil
}
func (e AudioEditions) MusicSource(event uint16) AudioEdition {
	if _, ok := FindMusicEvent(event); !ok {
		return EditionPC
	}
	if source := e.Playlist[event-0x19]; source != "" {
		return source.EffectivePreference()
	}
	return e.Music.EffectivePreference()
}
func (e AudioEditions) MusicSelection() AudioEdition {
	m := e.MusicSource(MusicEvents[0].Event)
	for _, event := range MusicEvents[1:] {
		if e.MusicSource(event.Event) != m {
			return "custom"
		}
	}
	return m
}
func (e *AudioEditions) SetMusicSource(event uint16, edition AudioEdition) {
	if _, ok := FindMusicEvent(event); !ok {
		return
	}
	for i, route := range MusicEvents {
		e.Playlist[i] = e.MusicSource(route.Event)
	}
	e.Playlist[event-0x19] = edition.EffectivePreference()
	if uniform := e.MusicSelection(); uniform != "custom" {
		e.SetAllMusic(uniform)
	}
}
func (e *AudioEditions) SetAllMusic(source AudioEdition) {
	e.Music = source.EffectivePreference()
	e.Playlist = MusicPlaylist{}
}
func (e AudioEditions) MenuSource() AudioEdition {
	if e.MenuEffects != "" {
		return e.MenuEffects.EffectivePreference()
	}
	return e.Effects.EffectivePreference()
}
