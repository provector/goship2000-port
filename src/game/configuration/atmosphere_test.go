package configuration

import (
	"os"
	"path/filepath"
	"testing"

	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
)

func TestSavedAtmosphere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.cfg")
	if err := os.WriteFile(path, []byte(`{"modern_visibility":true,"window_width":1600,"window_height":1200}`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Atmosphere != atmosphere.Defaults() {
		t.Fatal(doc.Config.Atmosphere)
	}
	want := atmosphere.Settings{Force: "Poor", GoodStart: 0, LimitedStart: 100, PoorStart: 95, Maximum: 0, Divergence: 0}
	doc.Config.Atmosphere = want
	for _, name := range []string{"original", "modern"} {
		if err = doc.Config.ApplyPortPreset(name); err != nil || doc.Config.Atmosphere != want {
			t.Fatal("preset", err)
		}
	}
	if err = doc.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Config.Atmosphere != want || got.Config.WindowWidth != 1600 || got.Config.WindowHeight != 1200 {
		t.Fatal(got.Config.Atmosphere)
	}
	if err = os.WriteFile(path, []byte(`{"atmosphere_debug":{"force_visibility":"invalid","good_fade_start":101,"limited_fade_start":61,"poor_fade_start":0,"maximum_attenuation":-1,"attenuation_divergence":101}}`), 0600); err != nil {
		t.Fatal(err)
	}
	want = atmosphere.Defaults()
	want.PoorStart = 0
	got, err = Load(path)
	if err != nil || got.Config.Atmosphere != want {
		t.Fatal(got, err)
	}
}

func TestPriorAtmosphereAndGrids(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.cfg")
	raw := []byte(`{"atmosphere_debug":{"good_fade_start":80,"limited_fade_start":60,"poor_fade_start":40,"maximum_attenuation":34},"runtime":{"drawing_distance":{"terrain":7,"objects":7}}}`)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Atmosphere != (atmosphere.Settings{Force: "Automatic", GoodStart: 80, LimitedStart: 60, PoorStart: 40, Maximum: 34, Divergence: 50}) {
		t.Fatal(doc.Config.Atmosphere)
	}
	d := doc.Config.Runtime.Distance
	terrain, objects := distance.Labels(false), distance.Labels(true)
	if len(terrain) != 9 || len(objects) != 9 || terrain[d.Terrain] != "19x19" || objects[d.Objects] != "17x17" || terrain[8] != "21x21" || objects[8] != "19x19" {
		t.Fatal(d, terrain, objects)
	}
}

func TestPoorFadeStartDefaultAndUpgrade(t *testing.T) {
	if DefaultConfig().Atmosphere.PoorStart != 0 {
		t.Fatal("fresh Poor fading must begin at the camera")
	}
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{`{"atmosphere_debug":{"maximum_attenuation":45}}`, 0},
		{`{"atmosphere_debug":{"maximum_attenuation":45,"poor_fade_start":10}}`, 10},
		{`{"atmosphere_debug":{"maximum_attenuation":45,"poor_fade_start":100}}`, 100},
	} {
		path := filepath.Join(t.TempDir(), "config.cfg")
		if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		d, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		want := atmosphere.Defaults()
		want.Maximum, want.PoorStart = 45, tc.want
		if d.Config.Atmosphere != want {
			t.Fatal(d.Config.Atmosphere, want)
		}
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		d, err = Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if d.Config.Atmosphere != want {
			t.Fatal(d.Config.Atmosphere, want)
		}
	}
}
