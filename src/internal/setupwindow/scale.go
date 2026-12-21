package setupwindow

import (
	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/internal/setupfont"
)

const (
	minColumns = 80
	minRows    = 25
	unitScale  = 4 // Scale is stored in integer quarters.
	minScale   = 2
	maxScale   = 12

	scalePress  tcell.Key = -4095
	scaleRepeat tcell.Key = -4094
)

// ScaleOptions callbacks run on the tview owner. A resize only affects the
// effective scale, so Changed is reserved for explicit preference edits.
type ScaleOptions struct {
	Preferred int
	Allow     func() bool
	Changed   func(int)
}

func largestScale(width, height int) int {
	return max(minScale, min(maxScale, width*unitScale/(minColumns*setupfont.Width), height*unitScale/(minRows*setupfont.Height)))
}

func gridSize(width, height, scale int) (cols, rows int) {
	return max(minColumns, width*unitScale/(setupfont.Width*scale)),
		max(minRows, height*unitScale/(setupfont.Height*scale))
}

func gridExtent(width, height, cols, rows, scale int) (int, int) {
	return min(width, (cols*setupfont.Width*scale+unitScale/2)/unitScale),
		min(height, (rows*setupfont.Height*scale+unitScale/2)/unitScale)
}

func cellAt(pixel, extent, cells int) int {
	// Sample at the pixel centre, using the same full extent as RenderCopy.
	// Compute from the origin to avoid rounding each fractional cell width.
	return max(0, min(cells-1, (2*pixel+1)*cells/(2*max(extent, 1))))
}

// adjustScale runs on the input owner. The SDL loop picks up the request
// without asking tview to wait for a resize event it must itself process.
func (h *host) adjustScale(delta int) {
	preferred, limit := int(h.preferredScale.Load()), int(h.scaleLimit.Load())
	effective := min(preferred, limit)
	next := max(minScale, min(limit, effective+delta))
	if next != effective {
		h.preferredScale.Store(int32(next))
		if h.scaleOptions.Changed != nil {
			h.scaleOptions.Changed(next)
		}
	}
}
