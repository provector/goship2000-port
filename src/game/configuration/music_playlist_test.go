package configuration

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestPlaylistLegacyAndExplicitPreferences(t *testing.T) {
	for _, e := range []AudioEdition{EditionPC, EditionAmiga} {
		var a AudioEditions
		if err := json.Unmarshal([]byte(`{"music_edition":"`+string(e)+`","effects_edition":"`+string(e)+`"}`), &a); err != nil {
			t.Fatal(err)
		}
		for _, r := range MusicEvents {
			if a.MusicSource(r.Event) != e {
				t.Fatal(r)
			}
		}
		if a.MenuSource() != e || a.Effects != e {
			t.Fatal(a)
		}
	}
	var a AudioEditions
	if err := json.Unmarshal([]byte(`{"music_edition":"amiga","music_playlist":{"office":"pc","special_loss":23,"future":"unknown"}}`), &a); err != nil {
		t.Fatal(err)
	}
	if a.MusicSelection() != "custom" || a.MusicSource(0x1e) != EditionAmiga || a.MusicSource(0x20) != EditionPC || a.MusicSource(0x1d) != EditionPC || a.MusicSource(0) != EditionPC {
		t.Fatal(a)
	}
}
func TestPlaylistBulkClearsSavedOverrides(t *testing.T) {
	d, _, err := Initialize(filepath.Join(t.TempDir(), Filename))
	if err != nil {
		t.Fatal(err)
	}
	d.Config.Audio.SetMusicSource(OfficeMusic, EditionAmiga)
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d, err = Load(d.Path)
	if err != nil || d.Config.Audio.MusicSelection() != "custom" {
		t.Fatal(d, err)
	}
	for _, e := range []AudioEdition{EditionAmiga, EditionPC} {
		d.Config.Audio.SetAllMusic(e)
		if err = d.Save(); err != nil {
			t.Fatal(err)
		}
		d, err = Load(d.Path)
		if err != nil || d.Config.Audio.MusicSelection() != e {
			t.Fatal(d, err)
		}
	}
}
