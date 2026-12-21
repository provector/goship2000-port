package menus

import (
	"bytes"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/internal/distance"
	"testing"
)

func TestD2Menu(t *testing.T) {
	g := graphicsOptions{row: 5}
	// The zero-value Integer backend locks both range bars.
	for _, row := range []int{5, 6} {
		g.row = row
		g.cycle(1)
		if d := g.draft.runtime.Distance; d != (distance.Settings{}) {
			t.Fatal("Integer range changed", row, d)
		}
	}
	g.row = 5
	g.draft.runtime.FloatingGeometry = true
	for i := 1; i <= distance.Extreme; i++ {
		g.cycle(1)
		d := &g.draft.runtime.Distance
		if d.Terrain != i || d.Objects != i-1 {
			t.Fatal(*d)
		}
		g.row = 6
		g.cycle(1)
		if d.Objects != i {
			t.Fatal(*d)
		}
		g.cycle(1)
		if d.Objects != i || d.Terrain != i {
			t.Fatal(*d)
		}
		g.cycle(-1)
		if d.Objects != i-1 {
			t.Fatal(*d)
		}
		g.cycle(1)
		g.row = 5
	}
	for i := distance.Extreme - 1; i >= 0; i-- {
		g.cycle(-1)
		if d := g.draft.runtime.Distance; d.Terrain != i || d.Objects != i {
			t.Fatal(d)
		}
	}
}
func TestD2Resume(t *testing.T) {
	a, _ := benchmarkScenes(t)
	for _, mode := range []string{"stepped", "smooth"} {
		cfg := configuration.Defaults()
		cfg.SetResolution("320x200")
		cfg.SetFramerate(mode)
		cfg.Distance = distance.Settings{DisableImproved: true, DisableObjectLOD: true, DisableVegetationLOD: true}
		q, e := NewFilmPlayback(a, rendererFilm(t), cfg)
		if e != nil {
			t.Fatal(e)
		}
		for q.reachedSteps < 16 && !q.Done {
			if e = q.Step(); e != nil {
				t.Fatal(e)
			}
		}
		if e = q.Resume(); e != nil {
			t.Fatal(e)
		}
		c, p := q.Engine, q.Preview()
		cockpitTarget(p)
		draw := func(d distance.Settings) []byte {
			cfg.Distance = d
			applyDisplay(c, cfg)
			im, e := c.renderRGBA(false, nil)
			if e != nil {
				t.Fatal(e)
			}
			if p.distance != d {
				t.Fatal(p.distance)
			}
			return bytes.Clone(im.Pix)
		}
		strict := cfg.Distance
		old := draw(strict)
		ref := p.FilmCheckpoint()
		history := bytes.Clone(p.worldFrame)
		mask := bytes.Clone(p.skyMask)
		for i := 0; i <= distance.Extreme; i++ {
			for j := 0; j <= i; j++ {
				draw(distance.Settings{Terrain: i, Objects: j})
				if diff := compareFilmCheckpoint(ref, p.FilmCheckpoint()); diff != "" || !bytes.Equal(history, p.worldFrame) {
					t.Fatal(i, j, diff)
				}
			}
		}
		if !bytes.Equal(old, draw(strict)) || !bytes.Equal(mask, p.skyMask) {
			t.Fatal(mode, "retained display after reset")
		}
	}
}

func TestAtmosphereForceAndOriginalBypass(t *testing.T) {
	p := RenderingPreview{visibility: render3d.Good}
	for force, want := range map[string]render3d.Visibility{"Automatic": render3d.Good, "Excellent": render3d.Excellent, "Good": render3d.Good, "Limited": render3d.Limited, "Poor": render3d.Poor} {
		p.Scene.FloatingGeometry = true
		p.atmosphere.Force = force
		p.distance = distance.Settings{}
		if p.displayVisibility().Attenuates() != (force == "Poor") {
			t.Fatal("Original", force)
		}
		p.distance.Terrain = 1
		if p.displayVisibility() != want {
			t.Fatal(force)
		}
	}
}

func TestDistanceSliderCombinations(t *testing.T) {
	g := graphicsOptions{}
	g.draft.runtime.FloatingGeometry = true
	terrainLabels := [...]string{"Original", "3.1 km", "4.1 km", "5.1 km", "6.1 km", "7.2 km", "8.2 km", "9.2 km", "10.2 km"}
	objectLabels := [...]string{"Original", "2.0 km", "3.1 km", "4.1 km", "5.1 km", "6.1 km", "7.2 km", "8.2 km", "9.2 km"}
	if len(terrainLabels) != len(distance.Labels(false)) || len(objectLabels) != len(distance.Labels(true)) {
		t.Fatal("range stops changed")
	}
	for terrain, name := range terrainLabels {
		g.row = 6
		for i := 0; i <= distance.Extreme; i++ {
			g.cycle(-1)
		}
		for level, objects := range objectLabels[:terrain+1] {
			if values := g.values(); values[5] != name || values[6] != objects {
				t.Fatal(terrain, level, values)
			}
			g.cycle(1)
		}
		if g.draft.runtime.Distance.Objects != terrain {
			t.Fatal("object endpoint", terrain)
		}
		g.row = 5
		g.cycle(1)
		if d := g.draft.runtime.Distance; d.Objects != terrain || d.Terrain != min(terrain+1, distance.Extreme) {
			t.Fatal(d)
		}
	}
}
