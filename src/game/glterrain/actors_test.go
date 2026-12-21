//go:build !headless || gl1

package glterrain

import (
	"os"
	"slices"
	"testing"

	"gunship2000-assets/game/assets"
	r "gunship2000-assets/game/render3d"
)

func TestPublishedActors(t *testing.T) {
	path := os.Getenv("GS2000_TEST_MISSIONS")
	if path == "" {
		t.Skip("requires prepared missions")
	}
	b, e := assets.LoadWorldAssets(path)
	if e != nil {
		t.Fatal(e)
	}
	sw, e := r.New(b)
	if e != nil {
		t.Fatal(e)
	}
	s := r.Scene{World: "EURO9", Resolution: "800x600", View: r.FullView(), FloatingGeometry: true, OwnshipID: "lead", Camera: r.Camera{Pose: r.Pose{H0: 240000, H1: 240000, Height: 4020}}}
	lead := r.Instance{ID: "lead", ModelID: 9, Callback: 1, Oriented: true, Pose: r.Pose{H0: 240000, H1: 241000, Height: 4020}}
	wing := lead
	wing.ID = "parked"
	wing.H0 += 210
	s.Instances = []r.Instance{lead, wing}
	m := BuildStatic(b, s)
	a := m.PrepareWorld(s, Entire, Entire, 800, 600)
	asset := b.Geometries[b.Models[9]]
	orig := slices.Clone(asset.Vertices)
	vs, _ := sw.NativeRingRotors(s, &r.VisualState{}, 1, map[string]bool{"lead": true, "parked": false})
	render := func() { m.Actors(&a, sw, &s, &vs) }
	render()
	if a.Dynamic.Ownship != 1 || a.Dynamic.Instances != 2 {
		t.Fatal(a.Dynamic)
	}
	q := &m.actors
	one, two := q.draws[0].m, q.draws[1].m
	if one == two || slices.Equal(one.vertices, two.vertices) {
		t.Fatal("running and parked rotors aliased")
	}
	first := slices.Clone(one.vertices)
	render()
	if q.draws[0].m != one || !slices.Equal(first, one.vertices) || !slices.Equal(orig, asset.Vertices) {
		t.Fatal("redraw changed the stream or rebuilt the mesh")
	}
	s.Camera.Angles[1] = 32768
	for range 100 {
		render()
	}
	if a.Dynamic.Instances != 0 || len(q.retired) != 0 {
		t.Fatal("offscreen actor lost its slot")
	}
	s.Camera.Angles[1] = 0
	s.Instances[0].ModelID = 35
	s.Instances[0].Callback = 0
	s.Instances[1] = s.Instances[0]
	s.Instances[1].ID = "other"
	for range 91 {
		render()
	}
	if a.Dynamic.Instances != 2 || q.draws[0].m != q.draws[1].m || len(q.retired) != 2 {
		t.Fatal("replacement, retirement or mesh sharing", a.Dynamic)
	}
	s.Instances = s.Instances[:1]
	s.Instances[0].Impact = true
	for i := range 28 {
		s.CombatPhase = uint16(i % 4)
		s.Instances[0].H1 = s.Camera.H1 + 4*(128+uint32(i/4)*256) // Camera depth uses quarter units.
		render()
		if a.Dynamic.Sprites != 1 || q.draws[0].m != q.cache[actorKey{sprite: i + 1}] {
			t.Fatalf("sprite %d: %+v", i, a.Dynamic)
		}
	}
	s.Instances = nil
	render()
	if a.Dynamic.Instances != 0 || len(q.draws) != 0 {
		t.Fatal("stale draws after removal")
	}
}
