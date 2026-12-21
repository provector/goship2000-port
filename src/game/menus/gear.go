package menus

import (
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/world"
)

// The original contact coordinate is a reference point, two units above
// support on landing. Some flight models have skids below that origin.
// Only adjust published instances, after horizontal berth separation.
func (p *RenderingPreview) supportFlight(scene render3d.Scene, private bool) (render3d.Scene, bool) {
	m := p.Initialized
	if m == nil || p.Renderer == nil || p.Renderer.Assets == nil {
		return scene, private
	}
	b := p.Renderer.Assets
	var objects []world.QueryObject
	for row := 0; row < min(5, len(m.Entities)); row++ {
		e := &m.Entities[row]
		if e.FlightSlot != row || e.Participation != 1 || e.AircraftID < 0 || e.ModelID < 0 || e.ModelID >= len(b.Models) {
			continue
		}
		in := findInstance(scene.Instances, e.ID)
		if in == nil || in.ModelID != e.ModelID {
			continue
		}
		g := b.Geometries[b.Models[in.ModelID]]
		if g == nil {
			continue
		}
		var bottom int16
		for _, v := range g.Vertices {
			bottom = min(bottom, v[1])
		}
		if bottom == 0 {
			continue
		}
		if objects == nil {
			objects = m.ContactObjects()
		}
		floor, ok := p.parkingFloor(in.H0, in.H1, objects)
		height := int(int16(in.Height))
		if !ok || height < int(floor)-2 || height > int(floor)+2-2*int(bottom) {
			continue
		}
		support := floor
		// Probe the authored feet on sloping terrain. Never choose a different
		// object (a hangar or the edge of a carrier) for a single skid.
		if len(b.Sine) > 0 {
			yaw := in.Angles[1]
			for _, v := range g.Vertices {
				if v[1] != bottom {
					continue
				}
				x := world.SourceCosAmplitude(yaw, v[0], b.Sine) - world.SourceSinAmplitude(yaw, v[2], b.Sine)
				z := world.SourceSinAmplitude(yaw, v[0], b.Sine) + world.SourceCosAmplitude(yaw, v[2], b.Sine)
				h, err := b.TerrainHeight(m.World, world.QueryPose{H0: in.H0 + uint32(int32(x)), H1: in.H1 + uint32(int32(z)), Height: 32767})
				if err == nil && h > support && int(h)-int(floor) <= -int(bottom) {
					support = h
				}
			}
		}
		lift := gearLift(height, int(floor), int(support), int(bottom))
		if lift <= 0 || height+lift > 32767 {
			continue
		}
		if !private {
			scene.Instances = append([]render3d.Instance(nil), scene.Instances...)
			private = true
			in = findInstance(scene.Instances, e.ID)
		}
		in.Height += uint16(lift)
	}
	return scene, private
}

// Blend to the normal origin through the first two gear depths of climb.
func gearLift(height, floor, support, bottom int) int {
	depth := -bottom
	if depth <= 0 {
		return 0
	}
	clearance := max(0, height-floor-2)
	return (depth + support - floor) * max(0, 2*depth-clearance) / (2 * depth)
}
