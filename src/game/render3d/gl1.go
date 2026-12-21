//go:build !headless || gl1

package render3d

import (
	"gunship2000-assets/game/world"
	"gunship2000-assets/internal/atmosphere"
	"image/color"
)

func AnchoredCluster(g *world.Geometry, p *world.Placement, q *world.Geometry) bool {
	return supportedCluster(g, p, q)
}

// The GL display owns its cache. Share policy, never raster workspace.
type FogPalette struct{ cache atmosphereBuffer }

func (f *FogPalette) Bands(profile atmosphere.Profile, p color.Palette) *[16][256]byte {
	if profile.Full <= profile.Start || profile.Maximum == 0 {
		return nil
	}
	f.cache.curve = profile.Curve
	return &f.cache.lookup(p, profile.Maximum).ink
}

const FogDistance = atmosphereRange

// The experiment consumes view constants, never projected vertices.
type TerrainLens struct {
	Rotation  [3][3]float64
	Center    Point
	Focal     [2]float64
	Near, Far float64
	Bounds    Rect
}

func TerrainCamera(s Scene, level int) TerrainLens {
	v, l := s.rasterView(), s.Layout()
	f := frame{scene: s, view: v, terrain: level, drawingGround: true}
	z := float64(int(1) << v.DepthScale)
	lens := TerrainLens{floatRotation(s.Camera.Angles, s.CameraFraction.Angles, true), v.Center, [2]float64{z * 256 * float64(l.Width) / Width, z * 256 * float64(l.PictureHeight) / Height}, 32, 4 * f.farPlane(), v.Bounds}
	if level == 9 {
		lens.Far = 760000
	}
	return lens
}

// Diagnostic oracle only. Clamping at the near plane is done after clipping.
func TerrainPixel(s Scene, x, y, z float64) [3]float64 {
	f := frame{scene: s, view: s.rasterView()}
	return f.projectFloat(transformFloat(x, y, z, floatRotation(s.Camera.Angles, s.CameraFraction.Angles, true)), f.view.DepthScale)
}
func TerrainOffsets(level int, height uint16, fn func(int, int)) {
	if level == 9 {
		return
	}
	if level == 0 {
		if int16(height) > 512 {
			for _, a := range outerCells {
				fn(a.x, a.z)
			}
		}
		for _, a := range innerCells {
			fn(a.x, a.z)
		}
		return
	}
	for _, a := range displayOrders[level] {
		fn(a.x, a.z)
	}
}

// StaticRole resolves the same authored descriptor as the software material registry.
func StaticRole(id, path string, p *world.Primitive) MaterialRole {
	role, _, _ := registeredMaterialUse(id, path, p)
	return role
}

// SkyAxis is the logical A->B edge of background's nested sky quads.
// Its clockwise normal is both the direction and the scale of subdivision.
func SkyAxis(s Scene, table []int16) [4]float32 {
	if s.GraphicsOptions&2 == 0 || len(table) == 0 {
		return [4]float32{}
	}
	a, c := s.Camera.Angles[0], s.Camera.Angles[2]
	sa, ca := Sine(a, table), Sine(a+0x4000, table)
	sc, cc := Sine(c, table), Sine(c+0x4000, table)
	h := -int16(s.Camera.Height << 1)
	x := (qmul(-qmul(ca, sc), h) + qmul(sa, sc)) >> 1
	y := (qmul(qmul(ca, cc), h) - qmul(sa, cc)) >> 1
	den := qmul(sa, h) + ca
	edge := [4]int16{x - cc, y - sc, x + cc, y + sc}
	var v [4]float32
	for i, n := range edge {
		q, err := idiv(int64(n)<<8, int64(den))
		if err != nil {
			return [4]float32{}
		}
		v[i] = float32(q)
		if s.Layout().Mapped() {
			v[i] = float32(int64(n)<<16/int64(den)) / 256
		}
	}
	center := s.view().Center
	return [4]float32{float32(center.X) + v[0], float32(center.Y) - v[1], v[1] - v[3], v[0] - v[2]}
}
