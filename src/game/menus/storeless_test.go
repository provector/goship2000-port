package menus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureWithoutCareer(t *testing.T) {
	c := missionController(t)
	dir := t.TempDir()
	for j := 0; j < 2; j++ {
		if j == 1 {
			c.Store = nil
		}
		if err := writeDevelopmentCheckpoint(dir, j, c); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, []string{"window-000.session.json", "window-001.session.json"}[j])
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]json.RawMessage
		if err = json.Unmarshal(b, &record); err != nil {
			t.Fatal(err)
		}
		if len(record["screen"]) == 0 {
			t.Fatal("missing screen")
		}
		for _, k := range []string{"save_revision", "scratch_save"} {
			if _, ok := record[k]; ok != (j == 0) {
				t.Fatal(k, j)
			}
		}
	}
}
