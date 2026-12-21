package rasterlayout

import "testing"

func TestAdditionalLayouts(t *testing.T) {
	for name, size := range map[string][2]int{"400x300": {400, 300}, "1600x1200": {1600, 1200}, "1920x1440": {1920, 1440}, "2880x2160": {2880, 2160}} {
		l := ByName(name)
		if l == nil || l.Width != size[0] || l.Height != size[1] || l.Top != 0 || l.PictureHeight != l.Height || l.Height > MaxHeight || FromPixels(l.Width*l.Height) != l || !l.Mapped() {
			t.Fatal(name)
		}
		check := func(edges, logical []int, phases []SamplePhase) {
			t.Helper()
			visits := make([]int, len(logical))
			for _, phase := range phases {
				for _, sample := range phase.Write {
					i, p := int(sample.Logical), int(sample.Physical)
					if p < edges[i] || p >= edges[i+1] || logical[p] != i || phase.Read[i] != sample.Physical {
						t.Fatal(name, i, p)
					}
					visits[p]++
				}
			}
			for at, n := range visits {
				if n != 1 {
					t.Fatal(name, at, n)
				}
			}
		}
		check(l.X[:], l.LogicalX, l.OverlayX)
		check(l.Y[:], l.LogicalY, l.OverlayY)
	}
}
