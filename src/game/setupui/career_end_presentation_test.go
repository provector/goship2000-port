package setupui

import (
	"path/filepath"
	"testing"

	"gunship2000-assets/game/configuration"
)

func TestCareerEndPresentationChoice(t *testing.T) {
	d, _, err := configuration.Initialize(filepath.Join(t.TempDir(), configuration.Filename))
	if err != nil {
		t.Fatal(err)
	}
	u := New(d)
	u.open("settings")
	row := settingRow(t, u, "career_end_presentation")
	s := u.settings[row]
	if d.Config.CareerEndPresentation != configuration.CareerEndPort || u.displayValue(s, &d.Config) != "Port" {
		t.Fatal("initial setting")
	}
	d.Config.CareerEndPresentation = ""
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d, err = configuration.Load(d.Path)
	if err != nil || d.Config.CareerEndPresentation != configuration.CareerEndPort {
		t.Fatal("missing setting must load as Port", err)
	}
	for _, want := range s.Choices {
		if err = s.Set(&d.Config, want); err != nil {
			t.Fatal(err)
		}
		if err = d.Save(); err != nil {
			t.Fatal(err)
		}
		d, err = configuration.Load(d.Path)
		if err != nil || d.Config.CareerEndPresentation != want {
			t.Fatal("reopened choice", want, err)
		}
	}
}
