package cockpit

import "testing"

func TestGL4LayerOwnership(t *testing.T) {
	var buf [320 * 401]byte
	d := Layer(buf[:])
	tags := d[logicalPixels:]
	if tags[0] != untouched || tags[logicalPixels-1] != untouched {
		t.Fatal("background")
	}
	PutLogical(d, 0, 0)
	CoverPanel(d, Rect{Left: 0, Top: 0, Right: 1, Bottom: 0})
	if tags[0] != 4 || tags[1] != 5 || tags[2] != 1 {
		t.Fatal("black, gap or bounds")
	}
	RemapLogical(d, 0, nil, 0x15)
	RemapLogical(d, 1, nil, 0xe8)
	if tags[0] != 12 || tags[1] != 37 {
		t.Fatal("panel and prompt")
	}
	PutLogical(d, 0, 31)
	if tags[0] != 0 || d[0] != 31 {
		t.Fatal("opaque text")
	}
	Layer(buf[:])
	if tags[0] != untouched || tags[1] != untouched || d[0] != 0 {
		t.Fatal("stale panel")
	}
	var table [256]byte
	table[12] = 4
	sw := make([]byte, logicalPixels)
	sw[2] = 12
	RemapLogical(sw, 2, table[:], 0x15)
	if sw[2] != 0x19 {
		t.Fatal("direct palette path")
	}
}
