package render3d

import (
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
	"image/color"
	"math"
)

// DrawDisplay is exclusively for the final presentation. Draw and Advance
// have no display policy, even when they share this renderer in the same tick.
func (r *Renderer) DrawDisplay(scene Scene, state *VisualState, dst []byte, prefs distance.Settings) (Stats, error) {
	return r.DrawAtmosphere(scene, state, dst, prefs, UnknownVisibility, nil)
}

// DrawAtmosphere accepts an optional active display palette. A missing
// descriptor preserves the historical presentation, including old films.
func (r *Renderer) DrawAtmosphere(scene Scene, state *VisualState, dst []byte, prefs distance.Settings, v Visibility, palette color.Palette) (Stats, error) {
	// This historical reference entry point retains the accepted GL5b table.
	s := atmosphere.Defaults()
	s.Profiles = s.Legacy()
	return r.DrawAtmosphereWithSettings(scene, state, dst, prefs, v, palette, s)
}

// DrawAtmosphereWithSettings applies the chosen parameters to the display draw.
func (r *Renderer) DrawAtmosphereWithSettings(scene Scene, state *VisualState, dst []byte, prefs distance.Settings, v Visibility, palette color.Palette, settings atmosphere.Settings) (Stats, error) {
	prefs = prefs.Normalized()
	if prefs.Terrain > 0 {
		// Fixed geometry deliberately keeps the original word projection and clip.
		// Override only this local copy. Do not feed this override into the camera.
		scene.FloatingGeometry = true
	}
	request := atmosphereRequest{profile: v.Profile(settings, prefs.Terrain), palette: palette}
	return r.draw(scene, state, dst, prefs, displayDraw, request)
}

// Keep the migration oracle for legacy percentage profiles.
func fadeParameters(v Visibility, s atmosphere.Settings) (int, float64) {
	if v < Good || v > Poor {
		return 100, 0
	}
	p := s.Legacy()[v-1]
	return int(math.Round(p.Start * 100 / atmosphere.Reference)), p.Maximum
}

// Visibility and grid eligibility are shared by both display backends.
func (v Visibility) Profile(s atmosphere.Settings, terrain int) atmosphere.Profile {
	if v < Excellent || v > Poor || v == Excellent && terrain < distance.Extreme || terrain == 0 && v != Poor {
		return atmosphere.Profile{}
	}
	return s.Independent()[v-1]
}

const extendedFar = 32768
const extendedExtent = 40000

// Preserve the original 25 offsets exactly. Each additional ring paints
// corners first, then each pair of edges from the corners toward the axes.
var displayOrders = func() (orders [distance.Extreme + 1][]cellOffset) {
	prev := append(append([]cellOffset{}, outerCells...), innerCells...)
	for level := 1; level < len(orders); level++ {
		k := level + 2
		ring := []cellOffset{{-k, k}, {k, k}, {k, -k}, {-k, -k}}
		for _, z := range []int{k, -k} {
			for j := k - 1; j > 0; j-- {
				ring = append(ring, cellOffset{-j, z}, cellOffset{j, z})
			}
			ring = append(ring, cellOffset{0, z})
		}
		for _, x := range []int{-k, k} {
			for j := k - 1; j > 0; j-- {
				ring = append(ring, cellOffset{x, j}, cellOffset{x, -j})
			}
			ring = append(ring, cellOffset{x, 0})
		}
		prev = append(ring, prev...)
		orders[level] = prev
	}
	return
}()

func (f *frame) register(p Pose) (int, world.Vertex, bool) {
	c := f.scene.Camera
	if f.objects == 0 {
		return Register(c, p)
	}
	if p.H0 >= 64*8192 || p.H1 >= 64*8192 {
		return 0, world.Vertex{}, false
	}
	// Only nearby objects can use the original camera-cell substitution.
	dx, dz := int64(p.H0)-int64(c.H0), int64(p.H1)-int64(c.H1)
	if dx >= -2049 && dx <= 2049 && dz >= -2049 && dz <= 2049 {
		return Register(c, p)
	}
	return CellIndex(p.H0, p.H1), world.Vertex{int16(p.H0&8191) - 4096, int16(p.Height), int16(p.H1&8191) - 4096}, true
}

func (f *frame) farPlane() float64 {
	if f.terrain > 0 && (f.drawingGround || f.objects > 0) {
		if f.terrain <= 5 {
			return 25600
		} // Keep D2 clip for earlier levels.
		// At 21x21 a corner can be 11 cells away on each axis.
		// With signed camera height that is ~32900 depth units at
		// quarter scale. Leave room for relief, retaining all prior clips.
		if f.terrain >= 8 {
			return 36000
		}
		return extendedFar
	}
	return 8192
}

func norm(v world.Vertex) float64 {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	return math.Sqrt(x*x + y*y + z*z)
}

// Origin-centred spheres remain valid under any model rotation. The 8x
// cluster bound covers both the source view deltas and anchored offsets.
func modelRadius(g *world.Geometry, vertices []world.Vertex) float64 {
	if g == nil || g.EmbeddedPreparation != world.EmbeddedOrdinary {
		return math.Inf(1)
	}
	if gen := g.Generator; gen != nil {
		s := gen.Shifts
		radius := max(math.Ldexp(1, int(s[0])), math.Hypot(math.Ldexp(1, int(s[1])), math.Ldexp(1, int(s[2]))))
		for _, d := range gen.ClusterDeltas {
			radius += 8 * math.Hypot(float64(d[0]), float64(d[1]))
		}
		return radius + 1
	}
	if len(vertices) == 0 {
		return math.Inf(1)
	}
	radius := 0.0
	for _, v := range vertices {
		radius = max(radius, norm(v))
	}
	if g.CompactCallback == 5 {
		radius *= 8
	} // screen-aligned source offsets
	return radius
}

// Cache only immutable template geometry. Live instances are checked
// separately at their own transformed position, using the active stream.
func (r *Renderer) cellRadius(c *world.Cell, g *world.Geometry) float64 {
	if v, ok := r.radii[c]; ok {
		return v
	}
	radius := modelRadius(g, g.Vertices)
	for _, a := range c.Attachments {
		for _, p := range a.Placements {
			m := r.Assets.Geometries[p.Geometry]
			if m != nil {
				radius = max(radius, norm(p.Position)+modelRadius(m, m.Vertices))
			}
		}
	}
	if r.radii == nil {
		r.radii = make(map[*world.Cell]float64)
	}
	r.radii[c] = radius
	return radius
}

// Only recheck failed source tests. Use the farthest possible denominator
// and projected axis intervals. Rounding padding includes Q14 truncation.
// A near-plane straddle stays eligible for the normal polygon clipper.
func (f *frame) intersects(v floatVertex, radius float64) bool {
	depth := radius*.251 + 2
	if v[2]+depth < 8 {
		return false
	}
	if v[2]-depth <= 8 {
		return true
	}
	view := f.scene.view()
	z := max(8, math.Ldexp(v[2]+depth, -int(view.DepthScale)))
	side := radius*.126 + 2
	b, c := view.Bounds, view.Center
	return v[0]-side <= z*float64(b.Right-c.X+2)/256 &&
		v[0]+side >= z*float64(b.Left-c.X-2)/256 &&
		v[1]-side <= z*float64(c.Y-b.Top+2)/256 &&
		v[1]+side >= z*float64(c.Y-b.Bottom-2)/256
}
func highFloat(v Vector) floatVertex {
	return floatVertex{float64(v[0]) / 65536, float64(v[1]) / 65536, float64(v[2]) / 65536}
}
