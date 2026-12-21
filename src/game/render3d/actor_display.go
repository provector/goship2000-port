//go:build !headless || gl1

package render3d

import (
	"gunship2000-assets/game/world"
	"math"
)

// DisplayActor is a borrowed snapshot. Vertices can belong to a per-instance
// rotor, a shared callback stream, or a private mutable model. No ticks here.
type DisplayActor struct {
	Geometry  *world.Geometry
	Vertices  []world.Vertex
	Rotation  [3][3]float64
	Position  [3]float64 // relative to the interpolated eye
	Sprite    int        // one based, zero for model geometry
	Billboard bool
}

func (r *Renderer) DisplayActor(s *Scene, state *VisualState, in Instance, objects int) (a DisplayActor, ok bool) {
	if in.H0 >= 64*8192 || in.H1 >= 64*8192 {
		return
	}
	f := frame{r: r, scene: *s, state: state, objects: objects}
	cell, _, registered := f.register(in.Pose)
	if !registered {
		return
	}
	n := objects + 1
	if objects == 0 && int16(s.Camera.Height) > 512 {
		n = 2
	}
	if objects != 9 {
		dx, dz := cell%64-int(s.Camera.H0/8192), 63-cell/64-int(s.Camera.H1/8192)
		if dx < -n || dx > n || dz < -n || dz > n {
			return
		}
	}
	q := s.InstanceFractions[in.ID]
	a.Position = [3]float64{float64(in.H0) - float64(s.Camera.H0), float64(int16(in.Height)) - float64(int16(s.Camera.Height)), float64(in.H1) - float64(s.Camera.H1)}
	for i := range a.Position {
		a.Position[i] += q.Position[i] - s.CameraFraction.Position[i]
	}
	v := a.Position
	view := floatRotation(s.Camera.Angles, s.CameraFraction.Angles, true)
	z := transformFloat(v[0], v[1], v[2], view)[2]
	c := r.Assets.Combat
	if in.Impact {
		if c == nil || z <= 16 {
			return
		}
		i := min(6, int(z)>>8)*4 + int(s.CombatPhase&3)
		a.Sprite = i + 1
		return a, i < len(c.ImpactSprites)
	}
	id := in.GeometryID
	if id == "" {
		if in.ModelID < 0 || in.ModelID >= len(r.Assets.Models) {
			return
		}
		id = r.Assets.Models[in.ModelID]
	}
	g := r.Assets.Geometries[id]
	if g == nil {
		return
	}
	if objects == 0 {
		near, _, limit := f.thresholds()
		if z >= float64(limit) || g.EmbeddedPreparation != world.EmbeddedOrdinary && math.Ldexp((math.Abs(v[0])+math.Abs(v[2]))*.5, -int(s.View.DepthScale)) >= float64(near) {
			return
		}
	}
	if in.MutableModel != nil {
		var err error
		if g, err = in.mutableGeometry(g); err != nil {
			return
		}
	}
	a.Geometry = g
	a.Vertices = f.vertexStream(g, in.ID)
	if c != nil && (in.GeometryID == c.Templates[0] || in.Explosion) && len(g.Vertices) > 0 && &a.Vertices[0] == &g.Vertices[0] {
		a.Vertices = append([]world.Vertex(nil), g.Vertices...)
		if in.GeometryID == c.Templates[0] && len(a.Vertices) > 5 {
			a.Vertices[5][2] = c.PhaseLengths[s.CombatPhase&3]
		}
		if in.Explosion {
			copy(a.Vertices, s.ExplosionVertices)
		}
	}
	if in.oriented() {
		a.Rotation = floatRotation(in.Angles, q.Angles, false)
	} else {
		for j := range 3 {
			a.Rotation[j][j] = 1
		}
	}
	a.Billboard = g.CompactCallback == 5 || g.EmbeddedPreparation == world.EmbeddedPlayerChaff
	return a, true
}
