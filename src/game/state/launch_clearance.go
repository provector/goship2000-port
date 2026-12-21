package state

import (
	"gunship2000-assets/game/world"
	"math"
	"sort"
)

// LaunchStation keeps a displaced follower at its safe station until it
// clears the obstructing roof plus underbody clearance. The normal formation
// draws and vertical control still run. Once airborne, retire this target.
func (m *InitializedMission) LaunchStation(actor int) (InitializedPose, bool) {
	if actor < 0 || actor >= len(m.launchParking) {
		return InitializedPose{}, false
	}
	spot := m.launchParking[actor].pose
	if spot == (InitializedPose{}) {
		return spot, false
	}
	if int16(m.Entities[actor].Pose.Height-spot.Height) >= m.launchParking[actor].rise {
		m.launchParking[actor] = launchBerth{}
		return spot, false
	}
	return spot, true
}

type launchBerth struct {
	pose InitializedPose
	rise int16
}

// ClearLaunchHangars acts only on a freshly expanded, grounded land formation.
// Do not edit the source template, route offsets, restored state or carrier
// berths. A conservative clearance envelope is a veto for a new spot, never
// sufficient reason to move an otherwise valid original slot.
func (m *InitializedMission) ClearLaunchHangars(w *world.Bundle) bool {
	if m.Switches&0x1800 != 0 || len(m.FlightRows) < 2 {
		return false
	}
	var blocked []int
	var rise [5]int16
	for _, i := range m.FlightRows {
		a := &m.Entities[i]
		if i == m.PlayerRow || !a.Visible || a.Kind != 0x20 && a.Kind != 0x21 {
			continue
		}
		for _, b := range m.Entities {
			if !b.Visible || b.Kind != 0x17 || (b.ModelID != 46 && b.ModelID != 88) {
				continue
			}
			// Model 46 at y=50. Its z=300 apron is flat, not a wall.
			dx, dz := int(a.Pose.H0)-int(b.Pose.H0), int(a.Pose.H1)-int(b.Pose.H1)
			if b.Pose.Angles[1]&0x4000 != 0 {
				dx, dz = dz, dx
			}
			dy := int(int16(a.Pose.Height)) - int(int16(b.Pose.Height))
			if dy < 0 || dy >= 50 || dx < -500 || dx > 500 || dz < -500 || dz > 500 {
				continue
			}
			inside := b.ModelID == 46 && -125 < dx && dx < 125 && -200 < dz && dz < 200
			// Tight parking is intentional. Only a centre in a solid building
			// justifies moving an existing station. Rotor and tail envelopes
			// constrain replacement positions below.
			tower := b.ModelID == 88 && -46 < dx && dx < 46 && -46 < dz && dz < 46
			if inside || tower {
				if rise[i] == 0 {
					blocked = append(blocked, i)
				}
				if b.ModelID == 88 {
					rise[i] = 264
				} else {
					rise[i] = max(rise[i], 160)
				}
			}
		}
	}
	if len(blocked) == 0 {
		return false
	}
	// Rank nearby apron points by distance, keeping a stable tie break.
	type step struct{ x, z, d2 int }
	var offsets []step
	for x := -1200; x <= 1200; x += 50 {
		for z := -1200; z <= 1200; z += 50 {
			if d := x*x + z*z; d <= 1200*1200 {
				offsets = append(offsets, step{x, z, d})
			}
		}
	}
	sort.SliceStable(offsets, func(i, j int) bool { return offsets[i].d2 < offsets[j].d2 })
	type footprint struct{ x, z int }
	bounds := make([]footprint, len(m.Entities))
	var objects []world.QueryObject
	for i, b := range m.Entities {
		if !b.Visible || b.ModelID < 0 || b.ModelID >= len(w.Models) {
			continue
		}
		g := w.Geometries[w.Models[b.ModelID]]
		if g == nil {
			continue
		}
		objects = append(objects, world.QueryObject{ModelID: b.ModelID, Pose: b.queryPose()})
		var x, z, r int
		for _, v := range g.Vertices {
			if v[1] <= 0 && b.FlightSlot < 0 {
				continue
			}
			u, vz := int(v[0]), int(v[2])
			x = max(x, u, -u)
			z = max(z, vz, -vz)
			r = max(r, u*u+vz*vz)
		}
		if b.FlightSlot >= 0 {
			// Full swept envelope, including tail and rotor, at any yaw.
			x = int(math.Ceil(math.Sqrt(float64(r))))
			z = x
		} else if b.Pose.Angles[1]&0x4000 != 0 {
			x, z = z, x
		}
		bounds[i] = footprint{x, z}
	}
	changed := false
	for _, i := range blocked {
		a := &m.Entities[i]
		radius := bounds[i].x + 20 // allow for small stationary motion during spin-up
		floor := int16(a.Pose.Height) - 2
	search:
		for _, d := range offsets {
			x, z := int(a.Pose.H0)+d.x, int(a.Pose.H1)+d.z
			if x < radius || z < radius {
				continue
			}
			// Read live positions so earlier reservations and pending slots both count.
			for j, b := range bounds {
				if j == i || b == (footprint{}) {
					continue
				}
				other := &m.Entities[j]
				dx, dz := int(other.Pose.H0)-x, int(other.Pose.H1)-z
				limit := radius
				if other.FlightSlot >= 0 {
					limit += b.x
				} else {
					dx = max(0, dx-b.x, -dx-b.x)
					dz = max(0, dz-b.z, -dz-b.z)
				}
				if dx*dx+dz*dz < limit*limit {
					continue search
				}
			}
			for _, probe := range [][2]int{{0, 0}, {radius, 0}, {-radius, 0}, {0, radius}, {0, -radius}} {
				q := world.QueryPose{H0: uint32(x + probe[0]), H1: uint32(z + probe[1]), Height: floor + 2}
				h, err := w.ContactHeight(m.World, q, objects)
				if err != nil || h != floor {
					continue search
				}
			}
			a.Pose.H0, a.Pose.H1 = uint32(x), uint32(z)
			m.launchParking[i] = launchBerth{a.Pose, rise[i]}
			m.syncEntity(i)
			changed = true
			break
		}
	}
	return changed
}
