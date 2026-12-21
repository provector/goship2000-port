package setupui

import (
	"os"
	"path/filepath"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/amigamusic"
)

// SETUP and runtime both use the current store. A pending store switch takes
// effect on the next launch. Cache full validation across menu visits.
type checkedAmigaPack struct {
	info  os.FileInfo
	valid bool
}

func (p *checkedAmigaPack) check(path string, validate func(string) error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		*p = checkedAmigaPack{}
		return
	}
	if p.info != nil && os.SameFile(info, p.info) && info.Size() == p.info.Size() && info.ModTime() == p.info.ModTime() {
		return
	}
	p.info = info
	p.valid = validate(path) == nil
}

type amigaAvailability struct{ audio, music checkedAmigaPack }

func (u *UI) refreshAmigaAvailability() {
	dir := filepath.Dir(u.Doc.Path)
	u.amiga.audio.check(filepath.Join(dir, amigaaudio.PackName), amigaaudio.Validate)
	u.amiga.music.check(filepath.Join(dir, amigamusic.PackName), amigamusic.Validate)
}
func (a amigaAvailability) unavailable(id string) string {
	switch id {
	case "music_edition":
		if !a.music.valid {
			return "Amiga music pack unavailable."
		}
	case "menu_effects_edition", "sim_effects_edition", "effects_edition", "speech_edition", "rotor_edition", "amiga_squad_formation_ambience":
		if !a.audio.valid {
			return "Amiga audio pack unavailable."
		}
	case "sound_preset":
		if !a.music.valid || !a.audio.valid {
			return "The Amiga preset requires both prepared audio and music packs."
		}
	}
	return ""
}
func (u *UI) availabilityHelp(id string) string {
	if msg := u.amiga.unavailable(id); msg != "" {
		return msg + " Configure Amiga Installation and select Rebuild Assets."
	}
	if id == "amiga_squad_formation_ambience" {
		return "Amiga sounds are available."
	}
	return ""
}
