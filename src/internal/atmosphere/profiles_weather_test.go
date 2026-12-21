package atmosphere

import (
	"encoding/json"
	"testing"
)

func TestWeatherLegacyProfiles(t *testing.T) {
	var old Weather
	if err := json.Unmarshal([]byte(`{"mode":"Combined","intensity":0,"density":95,"wind":51,"speed":0}`), &old); err != nil {
		t.Fatal(err)
	}
	w := old.Normalized()
	for i, e := range Effects[2:] {
		if w.Gains(e) != [4]int{0, 95, 51, 0} {
			t.Fatal("migration", e)
		}
		w.SetGains(e, [4]int{i, 2 * i, 3 * i, 4 * i})
	}
	w.Force = "Snow"
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var got Weather
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Force != "" || got.Mode != "Combined" {
		t.Fatal("force persisted")
	}
	for i, e := range Effects[2:] {
		if got.Gains(e) != [4]int{i, 2 * i, 3 * i, 4 * i} {
			t.Fatal("restore", e)
		}
	}
}
