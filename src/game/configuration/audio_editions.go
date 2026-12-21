package configuration

import "encoding/json"

type AudioEdition string

const (
	EditionPC    AudioEdition = "pc"
	EditionAmiga AudioEdition = "amiga"
)

func (e AudioEdition) EffectivePreference() AudioEdition {
	if e == EditionAmiga {
		return e
	}
	return EditionPC
}

// Recover each optional preference independently, including from old or malformed values.
func (e *AudioEdition) UnmarshalJSON(b []byte) error {
	var value string
	_ = json.Unmarshal(b, &value)
	*e = AudioEdition(value).EffectivePreference()
	if string(b) == `""` {
		*e = ""
	}
	return nil
}

type AudioEditions struct {
	Playlist    MusicPlaylist `json:"music_playlist"`
	MenuEffects AudioEdition  `json:"menu_effects_edition"` // Empty inherits the original effects_edition.
	Music       AudioEdition  `json:"music_edition"`
	Effects     AudioEdition  `json:"effects_edition"`
	Speech      AudioEdition  `json:"speech_edition"`
	Rotor       AudioEdition  `json:"rotor_edition"`
}

func UniformEditions(e AudioEdition) AudioEditions {
	return AudioEditions{Music: e, Effects: e, Speech: e, Rotor: e}
}

func (e AudioEditions) Preset() string {
	m := e.MusicSelection()
	if m == e.MenuSource() && m == e.Effects.EffectivePreference() && m == e.Speech.EffectivePreference() && m == e.Rotor.EffectivePreference() {
		return string(m)
	}
	return "custom"
}
