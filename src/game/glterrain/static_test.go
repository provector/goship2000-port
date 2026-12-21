//go:build !headless || gl1

package glterrain

import (
	"encoding/json"
	"gunship2000-assets/game/assets"
	r "gunship2000-assets/game/render3d"
	"maps"
	"os"
	"slices"
	"testing"
)

func TestStaticWorlds(t *testing.T) {
	path := os.Getenv("GS2000_TEST_MISSIONS")
	if path == "" {
		t.Skip("requires prepared missions")
	}
	b, e := assets.LoadWorldAssets(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range slices.Sorted(maps.Keys(b.Worlds)) {
		s := r.Scene{World: id, Resolution: "800x600", View: r.FullView(), Camera: r.Camera{Pose: r.Pose{H0: 240000, H1: 240000, Height: 4020}}}
		m := BuildStatic(b, s)
		row, _ := json.Marshal(m.Stats)
		t.Log(string(row))
		count := 0
		for _, c := range m.static.cells {
			count += len(c)
		}
		if count != m.Stats.Scenery || m.Stats.Unsupported != 0 {
			t.Errorf("%s missing geometry", id)
		}
		for _, p := range []int{0, 3, 8, Entire} {
			a := m.PrepareWorld(s, p, p, 800, 600)
			if a.Submitted == 0 || a.UploadBytes > m.Stats.InstanceBytes || p == Entire && a.Eligible != 4096 {
				t.Fatalf("%s %d %+v", id, p, a)
			}
			if a != m.PrepareWorld(s, p, p, 800, 600) {
				t.Fatal("unstable redraw")
			}
		}
	}
}
