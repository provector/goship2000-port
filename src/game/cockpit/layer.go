package cockpit

// Layer reuses ComposeMapped's ownership protocol. Set bits survive until
// the next opaque write. A zero ink with zero coverage bits is opaque black.
func Layer(storage []byte) []byte {
	d := storage[:draftSize]
	clear(d[:logicalPixels])
	for i := range d[logicalPixels : 2*logicalPixels] {
		d[logicalPixels+i] = untouched
	}
	d[2*logicalPixels] = 0
	return d
}

func CoverPanel(d []byte, b Rect) {
	for y := b.Top; y <= b.Bottom; y++ {
		for x := b.Left; x <= b.Right; x++ {
			d[logicalPixels+y*320+x] |= 4
		}
	}
}

// RemapLogical defers a destination lookup for a GPU-backed layer. Caption
// glyphs subsequently replace individual requests via PutLogical.
func RemapLogical(dst []byte, at int, table []byte, base byte) {
	if len(dst) == draftSize {
		if base == 0x15 {
			dst[logicalPixels+at] |= 8
		} else {
			if base == 0xe8 {
				dst[logicalPixels+at] |= 32
			} else if base == 0xc8 {
				dst[logicalPixels+at] |= 64
			} else {
				dst[logicalPixels+at] |= 16
			}
		}
		return
	}
	PutLogical(dst, at, table[dst[at]]+base)
}
