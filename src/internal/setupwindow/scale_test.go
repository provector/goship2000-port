package setupwindow

import "testing"

func TestScaleFitsMinimumGridAndKeepsMouseAligned(t *testing.T) {
	for _, size := range [][3]int{{640, 400, 3}, {640, 480, 3}, {800, 500, 4}, {960, 600, 4}, {1280, 720, 5}, {1280, 800, 6}, {1920, 1080, 8}, {2400, 1500, 12}} {
		width, height, want := size[0], size[1], size[2]
		if got := largestScale(width, height); got != want {
			t.Fatalf("%dx%d limit %d, want %d", width, height, got, want)
		}
		for scale := minScale; scale <= want; scale++ {
			cols, rows := gridSize(width, height, scale)
			x, y := gridExtent(width, height, cols, rows, scale)
			if cols < minColumns || rows < minRows || x > width || y > height || x != (cols*10*scale+2)/4 || y != (rows*20*scale+2)/4 {
				t.Fatal(size, scale, cols, rows, x, y)
			}
			for cell := range cols {
				if got := cellAt((2*cell+1)*x/(2*cols), x, cols); got != cell {
					t.Fatalf("scale %d column %d mapped to %d", scale, cell, got)
				}
			}
			for cell := range rows {
				if got := cellAt((2*cell+1)*y/(2*rows), y, rows); got != cell {
					t.Fatalf("scale %d row %d mapped to %d", scale, cell, got)
				}
			}
		}
	}
}

func TestScaleAdjustmentPreservesPreferenceWhenLimited(t *testing.T) {
	var saved int
	h := host{scaleOptions: ScaleOptions{Changed: func(quarters int) { saved = quarters }}}
	h.preferredScale.Store(8)
	h.scaleLimit.Store(minScale)
	h.adjustScale(1)
	h.adjustScale(-1)
	if saved != 0 || h.preferredScale.Load() != 8 {
		t.Fatal("small window altered preference")
	}
	h.scaleLimit.Store(8)
	h.adjustScale(-1)
	if saved != 7 || h.preferredScale.Load() != 7 {
		t.Fatal("explicit decrease not saved")
	}
	h.adjustScale(1)
	if saved != 8 || h.preferredScale.Load() != 8 {
		t.Fatal("explicit increase not saved")
	}
	h.scaleLimit.Store(3)
	h.adjustScale(-1)
	if saved != 2 || h.preferredScale.Load() != 2 {
		t.Fatal("0.50x choice not saved")
	}
}
