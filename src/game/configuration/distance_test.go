package configuration

import (
	"encoding/json"
	"gunship2000-assets/internal/distance"
	"path/filepath"
	"testing"
)

func TestD2Distances(t *testing.T) {
	path := filepath.Join(t.TempDir(), Filename)
	d, _, e := Initialize(path)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i <= distance.Extreme; i++ {
		for j := 0; j <= distance.Extreme; j++ {
			d.Config.Runtime.Distance = distance.Settings{Terrain: i, Objects: j, DisableImproved: j%2 == 1, DisableObjectLOD: i%2 == 1, DisableVegetationLOD: j%3 == 1}
			if e = d.Save(); e != nil {
				t.Fatal(e)
			}
			doc, e := Load(path)
			if e != nil {
				t.Fatal(e)
			}
			got := doc.Config.Runtime.Distance
			if got.DisableObjectLOD != (i%2 == 1) || got.DisableVegetationLOD != (j%3 == 1) || got.Terrain != i || got.Objects != min(i, j) || got.DisableImproved != (j%2 == 1) {
				t.Fatal(i, j, got)
			}
		}
	}
	for _, s := range []string{`{}`, `{"drawing_distance":{"terrain":42,"objects":5}}`} {
		var r RuntimeOptions
		if err := json.Unmarshal([]byte(s), &r); err != nil || r.Distance != (distance.Settings{}) {
			t.Fatal(s, r.Distance, err)
		}
	}
}
