package render3d

import (
	"gunship2000-assets/game/world"
	"math"
)

// Compile only immutable static templates. No guessed model numbers or
// screen-space tests on BSP nodes, animated streams, discs or attachments.
type sceneryTemplate struct {
	trees bool
	ink   byte
}

func compileScenery(g *world.Geometry) (sceneryTemplate, bool) {
	if g == nil || g.EmbeddedPreparation != world.EmbeddedOrdinary || len(g.Children) > 0 || len(g.PlaneGroups) > 0 {
		return sceneryTemplate{}, false
	}
	t := sceneryTemplate{}
	switch g.CompactCallback {
	case 1:
		if g.Generator == nil || g.Generator.Kind != "source_command3_five_clusters" || len(g.Generator.ClusterDeltas) != 4 || len(g.DirectGroups) != 10 {
			return t, false
		}
		t.trees = true
	case 3:
		// Small closed structures. Preserve other families including the
		// separate line, palm and disc callbacks without approximation.
		if g.Generator != nil || len(g.Vertices) != 8 || len(g.DirectGroups) != 9 {
			return t, false
		}
	default:
		return t, false
	}
	for i, group := range g.DirectGroups {
		p := group.Primitive
		if len(group.Children) != 0 || p == nil || p.Opcode != 3 || len(p.Indices) != 3 {
			return t, false
		}
		for _, idx := range p.Indices {
			if t.trees {
				if idx < 0 || idx/5 != i/2 {
					return t, false
				}
			} else if idx < 0 || idx >= len(g.Vertices) {
				return t, false
			}
		}
		if t.trees {
			if p.Colour != 0x24 || p.Indices[1] != 5*(i/2) {
				return t, false
			}
			t.ink = byte(p.Colour)
		} else {
			if byte(p.Colour) != byte(p.Colour>>8) || p.Colour == 0 || p.Colour == 0xffff {
				return t, false
			}
			if i == len(g.DirectGroups)/2 {
				t.ink = byte(p.Colour)
			}
		}
	}
	return t, true
}

// Called in painter order after the ordinary transform. Every point belongs
// to the same positive-depth projection interval. Its convex hull contains
// every projected triangle. Keep straddlers on the original clip path.
func (f *frame) drawScenery(t sceneryTemplate, item drawItem) bool {
	v := f.floatPoints
	if t.trees && len(v) != 25 || !t.trees && len(v) != 8 {
		return false
	}
	l := f.scene.Layout()
	scale := math.Ldexp(1, int(f.view.DepthScale))
	sx, sy := 256*float64(l.Width)/Width*scale, 256*float64(l.PictureHeight)/Height*scale
	c, b := f.view.Center, f.view.Bounds
	var pts [25]floatVertex
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, q := range v {
		if !(q[2] > 8*scale && q[2] < f.farPlane()) {
			return false
		}
		x, y := float64(c.X)+q[0]/q[2]*sx, float64(c.Y)-q[1]/q[2]*sy
		pts[i] = floatVertex{x, y, q[2]}
		left, right = min(left, x), max(right, x)
		top, bottom = min(top, y), max(bottom, y)
	}
	if right < float64(b.Left-2) || left > float64(b.Right+2) || bottom < float64(b.Top-2) || top > float64(b.Bottom+2) {
		f.stats.OutsideScenery++
		return true
	}
	// No proxy at a clip edge. A tiny proxy cannot grow outside the
	// original rounded silhouette or need a different near-plane decision.
	if !(left >= float64(b.Left) && right <= float64(b.Right) && top >= float64(b.Top) && bottom <= float64(b.Bottom)) {
		return false
	}
	size := max(right-left, bottom-top)
	if t.trees {
		if !f.vegetationLOD || size > 12 {
			return false
		}
		// Keep the five original crossed crowns at their individual positions.
		// Use one projected stroke per narrow crown. Retain the wider triangle
		// for intermediate sizes, including the original palette fill and ink.
		for i := 0; i < len(v); i += 5 {
			a, b, c, d := pts[i+1], pts[i+2], pts[i+3], pts[i+4]
			width1 := max(math.Abs(a[0]-d[0]), math.Abs(a[1]-d[1]))
			width2 := max(math.Abs(b[0]-c[0]), math.Abs(b[1]-c[1]))
			if max(width1, width2) > 1.25 {
				face := i / 5 * 2
				if width1 > width2 {
					face++
				}
				f.group(item.geometry.DirectGroups[face], nil, false, item.outline, false)
				continue
			}
			tip := floatPixel(pts[i])
			base := floatPixel(floatVertex{(a[0] + b[0] + c[0] + d[0]) * .25, (a[1] + b[1] + c[1] + d[1]) * .25})
			if f.haze != nil {
				f.setDepth(constantDepth(v[i][2]))
			}
			f.sceneryStroke(tip, base, t.ink)
		}
		f.stats.TreeProxies++
		return true
	}
	if !f.objectLOD || size > 3.5 {
		return false
	}
	// A tiny landmark keeps its dominant axis and both extremities.
	axis := 0
	if bottom-top > right-left {
		axis = 1
	}
	a, z := pts[0], pts[0]
	for _, p := range pts[1:len(v)] {
		if p[axis] < a[axis] {
			a = p
		}
		if p[axis] > z[axis] {
			z = p
		}
	}
	if f.haze != nil {
		f.setDepth(projectedDepth([]floatVertex{a, z}))
	}
	f.sceneryStroke(floatPixel(a), floatPixel(z), t.ink)
	f.stats.ObjectProxies++
	return true
}

// Both endpoints are inside the view. Opaque samples consume any earlier
// ground/sky recipe at the same painter position, even on a one-pixel line.
func (f *frame) sceneryStroke(a, b Point, ink byte) {
	w := f.scene.Layout().Width
	visitLine(a, b, func(x, y int) {
		i := y*w + x
		if f.haze != nil {
			f.haze.span(y, x, x, 1)
		}
		f.dst[i] = ink
		if f.styleMask != nil {
			f.styleMask[i] = 1
		}
		if f.scene.SkyMask != nil {
			f.scene.SkyMask[i] = byte(SurfaceOpaque)
		}
	})
	f.stats.Primitives++
}

// Placements are shared by all grid occurrences of a prepared cell.
// Only anchor complete, supported clusters. Never extrapolate across
// the cell boundary or move one crown independently on a slope.
func (r *Renderer) prepareTreeSupport() {
	r.anchored = make(map[*world.Placement]bool)
	for _, w := range r.Assets.Worlds {
		if w == nil {
			continue
		}
		for _, c := range w.Cells {
			ground := r.Assets.Geometries[c.Geometry]
			if ground == nil {
				continue
			}
			for _, a := range c.Attachments {
				for i := range a.Placements {
					p := &a.Placements[i]
					g := r.Assets.Geometries[p.Geometry]
					if r.scenery[g].trees && supportedCluster(ground, p, g) {
						r.anchored[p] = true
					}
				}
			}
		}
	}
}
func supportedCluster(ground *world.Geometry, p *world.Placement, g *world.Geometry) bool {
	x, z := int(p.Position[0]), int(p.Position[2])
	inside := func() bool { return x >= -4096 && x < 4096 && z >= -4096 && z < 4096 }
	if !inside() {
		return false
	}
	base, err := world.RegionHeight(ground.Heights, int16(x), int16(z), 32000)
	// Even a flat region is ambiguous when the authored root is offset.
	if err != nil || base != p.Position[1] {
		return false
	}
	for _, d := range g.Generator.ClusterDeltas {
		x += 8 * int(d[0])
		z += 4 * int(d[1])
		if !inside() {
			return false
		}
		h, err := world.RegionHeight(ground.Heights, int16(x), int16(z), 32000)
		if err != nil || h != base {
			return false
		}
	}
	return true
}
