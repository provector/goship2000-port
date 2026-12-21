//go:build !headless

package glterrain

import (
	"os"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/assets"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/internal/atmosphere"
)

// A side window shares only half a warped quad with an axial skin.
// The two Defenders submit this triangle on opposite sides of the skin.
func TestPanelDepthSplit(t *testing.T) {
	var m actorMesh
	panel := Vertex{Plane: [4]float32{1, 0, 0, -26}, XYZ: [3]float32{26, 0, 0}, Word: sharedDepth + 0x6868}
	m.vertices = append(m.vertices, panel)
	for _, x := range [][3]float32{{26, 44, 30}, {26, 40, 22}, {26, 16, 34}, {25, 16, 38}} {
		m.vertices = append(m.vertices, Vertex{XYZ: x, Plane: [4]float32{16331, 582, 1166, -473627}, Word: 0x5454})
	}
	m.indices = []uint32{1, 2, 3, 3, 4, 1}
	m.faces = 6
	m.refs = []int{0, 1, 2, 3, 4}
	m.sharePanelDepth()
	for i, k := range m.indices {
		want := m.vertices[[]int{1, 2, 3, 3, 4, 1}[i]]
		if i < 3 {
			want.Word += sharedDepth + 1<<16
		}
		if m.vertices[k] != want || m.vertices[m.refs[k]].XYZ != want.XYZ {
			t.Fatal(i, k, m.vertices[k])
		}
	}
}

// Measure only the moving window and footprint interiors. Whole-frame
// similarity is insensitive to severe interference in these small regions.
func TestActorContactPixels(t *testing.T) {
	if os.Getenv("GOSHIP2000_GL_PROBE") != "1" {
		t.Skip("requires GL context and prepared missions")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := assets.LoadWorldAssets(os.Getenv("GS2000_TEST_MISSIONS"))
	check(err)
	renderer, err := r.New(b)
	check(err)
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowUnfocused)
	rl.InitWindow(800, 600, "actor depth")
	defer rl.CloseWindow()
	d, err := Open(rl.GetProcAddress)
	check(err)
	defer d.Close()
	check(d.Patterns(b.TerrainFeedback))
	s := r.Scene{World: "EURO9", Resolution: "800x600", View: r.FullView(), FloatingGeometry: true, GraphicsOptions: b.GraphicsOptions | 16, PaletteBank: "DAY", OwnshipID: "lead"}
	mesh := BuildStatic(b, s)
	check(d.Upload(mesh))
	defer d.Unload()
	target, err := d.Target(800, 600)
	check(err)
	defer target.Close()
	var vs r.VisualState
	pal, err := renderer.Palette(s, &vs)
	check(err)
	prefs := atmosphere.Defaults()
	prefs.Profiles = prefs.Legacy()
	d.Lighting(pal, r.Excellent, prefs, 8)
	for _, c := range []struct{ id, x, y, x1, y1, rgb, min, max int }{
		{138, 409, 193, 432, 242, 0x3cb2aa, 20, 165},
		{200, 409, 193, 432, 242, 0x3cb2aa, 360, 510},
		{34, 270, 200, 536, 300, 0x4d5120, 4270, 4900},
		{42, 375, 210, 432, 238, 0x615900, 295, 350},
	} {
		for _, i := range []int{0, -2, -1, 1, 3, 5} {
			cam := r.Pose{H0: 164000, H1: 453966, Height: 92}
			in := r.Instance{ID: "lead", ModelID: c.id, Oriented: true, Pose: r.Pose{H0: cam.H0, H1: cam.H1 + 222, Height: 24}, Angles: [3]uint16{0, uint16(44000 + 96*i), 0}}
			pitch := -1800
			if c.id == 138 {
				in.Callback = 2
			}
			if c.id < 100 {
				pitch = -2600
				cam.Height = 29
				in.Height = 0
				in.H1 = cam.H1 + 100
				in.Angles[1] = uint16(24000 + 132*i)
			}
			s.Camera = r.Camera{Pose: cam, Angles: [3]uint16{uint16(pitch), 0, 0}}
			s.Instances = []r.Instance{in}
			batch := mesh.PrepareWorld(s, 8, 8, 800, 600)
			mesh.Actors(&batch, renderer, &s, &vs)
			target.Draw(batch, 0)
			check(d.Check())
			p := target.Pixels()
			n := 0
			for y := c.y; y < c.y1; y++ {
				for x := c.x; x < c.x1; x++ {
					k := (800*y + x) * 4
					if int(p[k])<<16|int(p[k+1])<<8|int(p[k+2]) == c.rgb {
						n++
					}
				}
			}
			if n < c.min || n > c.max {
				t.Errorf("model %d yaw %d: ink %06x covers %d, want %d..%d", c.id, in.Angles[1], c.rgb, n, c.min, c.max)
			}
		}
	}
}
