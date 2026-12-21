package configuration

import (
	"gunship2000-assets/internal/distance"
	"testing"
)

func TestGraphicsDeviceLevels(t *testing.T) {
	for i := 0; i <= 9; i++ {
		for j := 0; j <= i; j++ {
			g := GraphicsDevice{OpenGL: true}
			d := distance.Settings{}
			g.Adjust(&d, false, i)
			g.Adjust(&d, true, j)
			want := g.Levels(d)
			if want.Terrain != i || want.Objects != j {
				t.Fatal(g, d)
			}
			g.OpenGL = false
			if d.Normalized() != d || g.Levels(d) != d {
				t.Fatal(d)
			}
			g.OpenGL = true
			if g.Levels(d) != want {
				t.Fatal("preference lost")
			}
			g.Adjust(&d, false, -2)
			if got := g.Levels(d); got.Objects != min(j, max(0, i-2)) {
				t.Fatal(got)
			}
		}
	}
}
func TestGL2aRendererMappingAndDistanceRetention(t *testing.T) {
	for terrain := 0; terrain <= distance.Extreme; terrain++ {
		for objects := 0; objects <= terrain; objects++ {
			r := Defaults()
			r.Distance.Terrain, r.Distance.Objects = terrain, objects
			original := r.Distance
			g := GraphicsDevice{OpenGL: true, MapTerrain: true, MapObjects: true}
			for _, name := range []string{"Integer", "Floating", OpenGLLegacy, OpenGLEnhanced} {
				g.Cycle(&r, 1)
				if g.Renderer(r) != name || r.Distance != original {
					t.Fatal(name, g, r)
				}
				got := g.DisplayDistance(r)
				want := original
				switch name {
				case "Integer":
					want.Terrain, want.Objects = 0, 0
				case OpenGLLegacy, OpenGLEnhanced:
					want.Terrain, want.Objects = 9, 9
				}
				if got != want || name == "Integer" && r.FloatingGeometry || name != "Integer" && !r.FloatingGeometry {
					t.Fatal(name, got, want)
				}
			}
			if e := g.Select(&r, "other"); e == nil {
				t.Fatal("unknown mode accepted")
			}
		}
	}
}

func TestEntireMapReturnsToFiniteOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/" + Filename
	d, err := InitializePlayerAt(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.GPU.OpenGL = true
	for _, pair := range [][2]bool{{true, true}, {true, false}, {false, false}} {
		d.Config.GPU.MapTerrain, d.Config.GPU.MapObjects = pair[0], pair[1]
		if err = d.Save(); err != nil {
			t.Fatal(err)
		}
		d, err = LoadAt(path, dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := [2]bool{d.Config.GPU.MapTerrain, d.Config.GPU.MapObjects}; got != pair {
			t.Fatalf("reopened terrain/objects %v, confirmed %v", got, pair)
		}
	}
}
