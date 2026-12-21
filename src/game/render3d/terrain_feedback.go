package render3d

import (
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/rasterlayout"
)

func terrainFeedbackAdmitted(terrain bool, worldID string, opcode byte, word uint16) bool {
	phil := worldID == "PHIL1" || worldID == "PHIL2" || worldID == "PHIL3"
	return terrain && phil && opcode >= 3 && opcode <= 6 && word >= 0x70 && word <= 0x8c && word&3 == 0
}

// Only compact leaf triangles and fruit/crown discs use presentation feedback.
// Trunks, other memory fills and the avionics reference keep their original fill.
func (f *frame) foliageFeedback(p world.Primitive) *world.TerrainFeedback {
	if !FoliagePattern(f.compactCallback, p) {
		return nil
	}
	if f.scene.SourceFillReference || f.scene.GraphicsOptions&1 == 0 || f.scene.MaterialCarrier != nil || !f.r.Assets.TerrainFeedback.Ready() {
		return nil
	}
	return f.r.Assets.TerrainFeedback
}

// fillTerrainFeedbackSpan preserves source per-span AX seed, odd leading DL,
// paired XOR feedback and logical320 addressing. The source CS contribution is
// a periodic prepared sequence; mutable DS is explicitly omitted. No state,
// world UV, clock, RNG, float or per-pixel allocation belongs to this material.
func fillTerrainFeedbackSpan(dst []byte, y, l, r int, lo byte, feedback *world.TerrainFeedback) {
	if len(dst) == Width*Height*4 {
		first, last := l/2, r/2
		a, h := lo, lo^7
		u := first
		base := y * (Width * 2)
		if (last-first+1)&1 != 0 {
			putTerrainLogical(dst, base, l, r, u, a)
			u++
		}
		for u <= last {
			q := (h ^ feedback.Low2((y/2)*Width+u)) & 3
			a ^= q
			h = q ^ a
			putTerrainLogical(dst, base, l, r, u, a)
			putTerrainLogical(dst, base, l, r, u+1, h)
			u += 2
		}
		return
	}
	if rasterlayout.MappedPixels(len(dst)) {
		layout := rasterlayout.FromPixels(len(dst))
		var logical [Width]byte
		terrainLogicalSpan(logical[:], layout.LogicalY[y], layout.LogicalX[l], layout.LogicalX[r], lo, feedback)
		expandLogicalSpan(dst[y*layout.Width:], l, r, layout, logical[:])
		return
	}
	terrainLogicalSpan(dst[y*Width:], y, l, r, lo, feedback)
}
func terrainLogicalSpan(row []byte, y, l, r int, lo byte, feedback *world.TerrainFeedback) {
	x := l
	a, h := lo, lo^7
	base := y * Width
	if (r-l+1)&1 != 0 {
		row[x] = a
		x++
	}
	for x <= r {
		at := base + x
		q := (h ^ feedback.Low2(at)) & 3
		a ^= q
		h = q ^ a
		row[x], row[x+1] = a, h
		x += 2
	}
}

func putTerrainLogical(dst []byte, base, l, r, logicalX int, colour byte) {
	x := logicalX * 2
	if x >= l && x <= r {
		dst[base+x] = colour
	}
	if x+1 >= l && x+1 <= r {
		dst[base+x+1] = colour
	}
}

// FoliagePattern identifies a prepared callback and operation together.
// Buildings and other actors can reuse the same palette words.
func FoliagePattern(callback int, p world.Primitive) bool {
	switch callback {
	case 1:
		if p.Opcode != 3 || p.Colour != 0x24 {
			return false
		}
	case 4:
		if p.Opcode != 3 || (p.Colour != 0x24 && p.Colour != 0x26 && p.Colour != 0x28) {
			return false
		}
	case 5:
		if p.Opcode != 1 || (p.Colour != 0x20 && p.Colour != 0xb0) {
			return false
		}
	default:
		return false
	}
	return true
}

// DisplayFeedback admits previously unresolved memory operations only on
// identified slices. This is a fill, not a new field owner. In particular it
// cannot take ownership from the separate 84-family and rotor recipes.
func DisplayFeedback(g *world.Geometry, p world.Primitive, terrain bool) bool {
	if g == nil {
		return false
	}
	if terrain && p.Opcode == 4 {
		switch g.SourceHash {
		case "8f73fc0bf615e619f57af6bb238ab843dba792f6adf786b1d28a7aab7d52559f":
			return p.Colour == 0x24 // world/EURO7/cell/29
		case "b7ac452a9257f5fba36e3eebfb48cca1250030d861ef9eb0be7bb2807974c6da":
			return p.Colour == 0x27 // world/EURO7/cell/35
		case "dd89a0915e5bf5dcdaf5d72e1dc244d856c031d1314785fb563d6279b1873641":
			return p.Colour == 0x26 // world/EURO8/cell/45

		}
	}
	if !terrain {
		return p.Colour == 0x98 && g.Name == "Wreck" && p.Opcode >= 4 && p.Opcode <= 6 ||
			p.Colour == 0x9c && g.ID == "effects/projectile-0" && p.Opcode == 3
	}
	return false
}
