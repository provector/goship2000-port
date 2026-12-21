//go:build !headless || gl1

package glterrain

// The terrain water animation ramp belongs to the source polygon, before
// palette selection. Match its paired and screen-door fills only in ground
// meshes. Models can use the same inks for unrelated details.
func waterFill(w int) bool {
	hi, lo := w>>8, w&255
	return hi >= 16 && hi <= 20 && (lo == 0 || lo >= 16 && lo <= 20)
}

// Dust is local, so a 16 m footprint is enough for its emitter. Cache
// 32x32 bits per shared mesh in the tail of the existing contour texture.
// Each of the 64 half rows is a 16-bit integer, exact even on GLES highp.
// The visible surface itself uses the actual triangle boundary.
func (t *Terrain) appendCoast() {
	const directory = 171 // 4096 addresses / 24 floats per contour row
	var offsets [directory][6][4]float32
	seen := map[int]int{}
	for i, k := range t.grid {
		start, ok := seen[k]
		if !ok {
			m := t.parts[k]
			start = len(t.contours)
			var mask [3][6][4]float32
			for j := m.First; j < m.First+m.Count; j += 3 {
				a, b, c := t.Vertices[t.Indices[j]], t.Vertices[t.Indices[j+1]], t.Vertices[t.Indices[j+2]]
				if !waterFill(int(a.Word) & 65535) {
					continue
				}
				for y := range 32 {
					for x := range 32 {
						px, pz := float32(x*256-3968), float32(y*256-3968)
						cross := func(u, v Vertex) float32 {
							return (v.XYZ[0]-u.XYZ[0])*(pz-u.XYZ[2]) - (v.XYZ[2]-u.XYZ[2])*(px-u.XYZ[0])
						}
						l, r, s := cross(a, b), cross(b, c), cross(c, a)
						if l+r+s != 0 && (min(l, r, s) >= 0 || max(l, r, s) <= 0) {
							n := 2*y + x/16
							f := &mask[n/24][n%24/4][n%4]
							*f = float32(int(*f) | 1<<(x%16))
						}
					}
				}
			}
			t.contours = append(t.contours, mask[:]...)
			seen[k] = start
		}
		offsets[i/24][i%24/4][i%4] = float32(start)
	}
	t.contours = append(t.contours, offsets[:]...)
}
