//go:build !headless || gl1

package render3d

// PanelActor mirrors DrawModelPreview's unscaled identity view. The
// translation carries signed source words, with four world units per word.
func (r *Renderer) PanelActor(s *Scene, state *VisualState, in Instance) (a DisplayActor, ok bool) {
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
	g, err := in.mutableGeometry(g)
	if err != nil {
		return
	}
	f := frame{r: r, scene: *s, state: state}
	a.Geometry = g
	a.Vertices = f.vertexStream(g, in.ID)
	a.Position = [3]float64{4 * float64(int16(in.H0)), 4 * float64(int16(in.Height)), 4 * float64(int16(in.H1))}
	a.Rotation = floatRotation(in.Angles, s.InstanceFractions[in.ID].Angles, false)
	return a, true
}
