package setupui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/configuration"
)

func TestFormationAmbienceIsIndependentOfSoundPreset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	if err := os.WriteFile(filepath.Join(dir, "config.cfg"), []byte(`{"format_version":1,"music_volume":46}`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, _, err := configuration.Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.AmigaSquadFormationAmbience {
		t.Fatal("older installation enabled ambience")
	}
	ui := New(doc)
	ui.open("settings")
	row := settingRow(t, ui, "amiga_squad_formation_ambience")
	if row != settingRow(t, ui, "amiga_installation")+1 {
		t.Fatal("formation row is outside the installation settings")
	}
	ui.activate(row)
	if doc.Config.AmigaSquadFormationAmbience || !strings.Contains(ui.Help.GetText(false), "unavailable") {
		t.Fatal("enabled formation without prepared bank")
	}
	// The persistence matrix is independent of pack parsing, covered separately.
	ui.amiga.audio.valid = true
	rows := soundEditionRows()
	for mask := 0; mask < 32; mask++ {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%02d/%t", mask, enabled), func(t *testing.T) {
				for i, rs := range rows[1:] {
					val := "pc"
					if mask&(1<<i) != 0 {
						val = "amiga"
					}
					if err := rs.Set(&doc.Config, val); err != nil {
						t.Fatal(err)
					}
				}
				if doc.Config.AmigaSquadFormationAmbience != enabled {
					ui.change(row, "")
				}
				if err := doc.Save(); err != nil {
					t.Fatal(err)
				}
				saved, err := configuration.Load(path)
				if err != nil {
					t.Fatal(err)
				}
				expected := "custom"
				if mask == 0 {
					expected = "pc"
				} else if mask == 31 {
					expected = "amiga"
				}
				if saved.Config.AmigaSquadFormationAmbience != enabled || rows[0].Get(&saved.Config) != expected || saved.Config.Audio != doc.Config.Audio || saved.Config.MusicVolume != 46 {
					t.Fatal("persisted settings disagree", saved.Config.Audio)
				}
				for _, preset := range []string{"amiga", "pc"} {
					if err := rows[0].Set(&saved.Config, preset); err != nil || saved.Config.AmigaSquadFormationAmbience != enabled {
						t.Fatal("preset changed formation ambience", err)
					}
				}
			})
		}
	}
	if pack := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK"); pack != "" {
		b, err := os.ReadFile(pack)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, amigaaudio.PackName), b, 0600); err != nil {
			t.Fatal(err)
		}
		ui.refreshAmigaAvailability()
		ui.showHelp("amiga_squad_formation_ambience")
		if !strings.Contains(ui.Help.GetText(false), "sounds are available") {
			t.Fatal(ui.Help.GetText(false))
		}
	}
}
