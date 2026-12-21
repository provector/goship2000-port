package render3d

import (
	"image/color"
	"math"
	"testing"

	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
)

func TestPhysicalAtmosphere(t *testing.T) {
	defaults := atmosphere.Defaults()
	if atmosphereRange != 73728 || defaults != (atmosphere.Settings{Force: "Automatic", GoodStart: 85, LimitedStart: 40, PoorStart: 0, Maximum: 50, Divergence: 50}) {
		t.Fatal(defaults)
	}
	s := Scene{Resolution: "320x200", View: FullView()}
	f := frame{scene: s, view: s.rasterView(), dst: make([]byte, s.TargetPixels())}
	h := new(atmosphereBuffer)
	for i := 1; i <= distance.Extreme; i++ {
		f.terrain = i
		for j := 0; j <= i; j++ {
			f.objects = j
			for _, q := range []struct {
				percent int
				onset   float64
			}{{defaults.GoodStart, 62668.8}, {defaults.LimitedStart, 29491.2}, {defaults.PoorStart, 0}, {10, 7372.8}} {
				h.begin(&f, q.percent)
				if math.Abs(h.start*atmosphereRange-q.onset) > 1e-9 {
					t.Fatal(q)
				}
				// The first nonzero band is half a quantization step after onset.
				for _, r := range []float64{1, max(1, q.onset-1), q.onset + 1, 30000, q.onset + (73728-q.onset)*.48, 73728, 98000} {
					h.plane = constantDepth(r / 4)
					want := byte(math.Round(15 * max(0., min(1., (r-q.onset)/(73728-q.onset)))))
					if got := h.sample(h.cx, h.cy); got != want {
						t.Fatal(i, j, q, r, got, want)
					}
				}
			}
		}
	}
	pal := make(color.Palette, 256)
	for i := range pal {
		pal[i] = color.Gray{Y: byte(i)}
	}
	pal[174] = color.Gray{Y: 200}
	for _, strength := range []float64{45, 0, 100, 37.5, 37, 45} {
		lut := h.lookup(pal, strength)
		for k, row := range lut.ink {
			u := float64(k) / 15
			expected := byte(math.Round(2 * strength * u * u * (3 - 2*u)))
			if pal[row[0]] != (color.Gray{Y: expected}) {
				t.Fatal(k, strength, row[0], expected)
			}
		}
	}
}

func TestOuterDiagonal(t *testing.T) {
	f := frame{terrain: 8, drawingGround: true}
	depth := math.Sqrt(2*math.Pow(11*8192, 2)+math.Pow(32768, 2)) / 4
	if depth <= 32768 || f.farPlane() <= depth || depth+2500 >= extendedExtent {
		t.Fatal(depth, f.farPlane())
	}
	f.terrain = 7
	if f.farPlane() != 32768 {
		t.Fatal("19x19 clip changed")
	}
}

func TestAttenuationDivergence(t *testing.T) {
	for _, tc := range []struct {
		base, divergence    int
		good, limited, poor float64
	}{
		{50, 0, 50, 50, 50}, {50, 25, 37.5, 50, 62.5}, {50, 50, 25, 50, 75},
		{50, 75, 12.5, 50, 87.5}, {50, 100, 0, 50, 100}, {40, 50, 20, 40, 60},
		{70, 50, 35, 70, 100}, {100, 0, 100, 100, 100}, {100, 100, 0, 100, 100},
		{0, 0, 0, 0, 0}, {0, 50, 0, 0, 0}, {0, 100, 0, 0, 0}, {51, 13, 44.37, 51, 57.63},
	} {
		cfg := atmosphere.Defaults()
		cfg.Maximum, cfg.Divergence = tc.base, tc.divergence
		for _, q := range []struct {
			v        Visibility
			start    int
			strength float64
		}{
			{UnknownVisibility, 100, 0}, {Excellent, 100, 0}, {Good, 85, tc.good}, {Limited, 40, tc.limited}, {Poor, 0, tc.poor},
		} {
			start, strength := fadeParameters(q.v, cfg)
			if start != q.start || strength != q.strength {
				t.Fatalf("base %d divergence %d visibility %d: got (%d, %g), want (%d, %g)", tc.base, tc.divergence, q.v, start, strength, q.start, q.strength)
			}
		}
	}
}
