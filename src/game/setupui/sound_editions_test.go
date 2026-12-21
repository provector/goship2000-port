package setupui

import (
	"encoding/json"
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestSoundEditionCombinations(t *testing.T) {
	rows := soundEditionRows()
	for mask := 0; mask < 32; mask++ {
		var c configuration.Config
		c.MusicVolume = 37
		c.MusicEnabled = true
		for i, s := range rows[1:] {
			v := "pc"
			if mask&(1<<i) != 0 {
				v = "amiga"
			}
			if err := s.Set(&c, v); err != nil {
				t.Fatal(err)
			}
		}
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var loaded configuration.Config
		if err = json.Unmarshal(b, &loaded); err != nil {
			t.Fatal(err)
		}
		expected := "custom"
		if mask == 0 {
			expected = "pc"
		} else if mask == 31 {
			expected = "amiga"
		}
		if rows[0].Get(&loaded) != expected || loaded.Audio != c.Audio || loaded.MusicVolume != 37 || !loaded.MusicEnabled {
			t.Fatalf("mask %d: %+v", mask, loaded.Audio)
		}
		for _, preset := range []string{"pc", "amiga"} {
			rows[0].Set(&loaded, preset)
			for _, s := range rows[1:] {
				if s.Get(&loaded) != preset {
					t.Fatal(s.ID)
				}
			}
		}
	}
	var legacy configuration.AudioConfig
	if err := json.Unmarshal([]byte(`{"music_edition":123,"effects_edition":"unknown","speech_edition":"amiga"}`), &legacy); err != nil || legacy.Music.EffectivePreference() != configuration.EditionPC || legacy.Effects.EffectivePreference() != configuration.EditionPC || legacy.Speech != configuration.EditionAmiga || legacy.Rotor.EffectivePreference() != configuration.EditionPC {
		t.Fatal(legacy, err)
	}
}
