package configuration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupScalePreferenceLoadAndSave(t *testing.T) {
	for _, test := range []struct {
		json string
		want int
	}{
		{`{}`, 4},
		{`{"setup_ui_scale_quarters":7}`, 7},
		{`{"setup_ui_scale_quarters":12}`, 12},
		{`{"setup_ui_scale_quarters":13}`, 4},
		{`{"setup_ui_scale_quarters":3}`, 3},
		{`{"setup_ui_scale_quarters":2}`, 2},
		{`{"setup_ui_scale_quarters":1}`, 4},
		{`{"setup_ui_scale_quarters":1.25}`, 4},
		{`{"setup_ui_scale_quarters":"wrong"}`, 4},
		{`{"setup_ui_scale_quarters":null}`, 4},
	} {
		p := filepath.Join(t.TempDir(), "config.cfg")
		if err := os.WriteFile(p, []byte(test.json), 0600); err != nil {
			t.Fatal(err)
		}
		doc, err := Load(p)
		if err != nil {
			t.Fatal(test.json, err)
		}
		if doc.Config.SetupUIScaleQuarters != test.want {
			t.Fatal(test.json, doc.Config.SetupUIScaleQuarters)
		}
		doc.Config.SetupUIScaleQuarters = 2
		if err = doc.Save(); err != nil {
			t.Fatal(err)
		}
		again, err := Load(p)
		if err != nil || again.Config.SetupUIScaleQuarters != 2 {
			t.Fatal("scale did not reopen", err)
		}
	}
}
