package cockpit

import "maps"

// PrepareLongbow runs once after loading the verified CPIT indices. Old and
// new packs share the same verified cockpit banks. The alternate view shares the font,
// sprite and LUT banks, but never changes the historical Apache definition.
func (a *Assets) PrepareLongbow() {
	const key = "APA_CPIT.PIC"
	apa, com := a.Images[key], a.Images["COM_CPIT.PIC"]
	art := apa
	art.Pixels = append([]byte(nil), apa.Pixels...)
	art.FullMask = append([]byte(nil), apa.FullMask...)
	// Prepare only the donor bank needed by the supplied layout.
	tile := func(x, y, w, h, u, v int) {
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				pos := (v+j)*320 + u + i
				if art.FullMask[pos] != 0 {
					art.Pixels[pos] = apa.Pixels[(y+j)*320+x+i]
				}
			}
		}
	}
	// Continue the dark, stippled panel surface behind the rearranged instruments.
	for y := 108; y < 200; y++ {
		for x := 0; x < 320; x++ {
			k := y*320 + x
			if art.FullMask[k] != 0 && (x >= 90 && x < 230 || x >= 75 && x < 258 && y >= 118 || x >= 42 && x < 278 && y >= 136 || x >= 21 && x < 304 && y >= 145 || x >= 12 && x < 309 && y >= 154 || y >= 169) {
				art.Pixels[k] = apa.Pixels[(119+y%4)*320+85+x%4]
			}
		}
	}
	tile(130, 178, 76, 22, 122, 110)
	tile(237, 142, 28, 18, 93, 113)
	tile(12, 162, 53, 24, 199, 109)

	// Port side, speed, countermeasures, rotor, collective, fuel and engines.
	tile(92, 110, 36, 37, 43, 130)
	tile(265, 142, 25, 18, 18, 146)
	tile(75, 160, 17, 40, 25, 160)
	tile(93, 175, 36, 25, 43, 175)
	tile(286, 166, 14, 30, 10, 169)
	// Starboard side, altitude, heading, climb and artificial horizon.
	tile(200, 111, 37, 37, 242, 132)
	tile(237, 113, 25, 28, 279, 141)
	tile(200, 149, 36, 29, 242, 170)
	tile(92, 148, 37, 29, 278, 170)
	tile(299, 168, 12, 16, 304, 153)
	// Reuse the outer COM keys without resampling the key faces. Both
	// apertures use APA's screen ink, dimensions and green indexed remap.
	for n := 0; n < 2; n++ {
		x := 79 + 81*n
		for j := 0; j < 66; j++ {
			for i := 0; i < 81; i++ {
				sx, sy := 60+100*n+i, 109+j
				if i >= 40 {
					sx += 19
				}
				if j >= 33 {
					sy += 6
				}
				art.Pixels[(134+j)*320+x+i] = com.Pixels[sy*320+sx]
			}
		}
		l, top := x+10, 145
		tile(134, 113, 62, 43, l, top)
	}
	// The LB tile bank above is a preparation input only. Start again
	// with an untouched canopy and place Concept 5 in contributor order.
	banks := map[string][]byte{"LB": art.Pixels, "APA": apa.Pixels, "KIA": a.Images["KIA_CPIT.PIC"].Pixels, "COB": a.Images["COB_CPIT.PIC"].Pixels}
	art.Pixels = append([]byte(nil), apa.Pixels...)
	for _, r := range conceptPanel {
		for j := 0; j < int(r.count); j++ {
			k := int(r.start) + j
			if art.FullMask[k] != 0 {
				art.Pixels[k] = r.ink
			}
		}
	}
	place := func(bank string, x, y, w, h, u, v, width int) {
		for j := 0; j < h; j++ {
			for i := 0; i < width; i++ {
				k := (v+j)*320 + u + i
				if art.FullMask[k] != 0 {
					art.Pixels[k] = banks[bank][(y+j)*320+x+(2*i+1)*w/(2*width)]
				}
			}
		}
	}
	place("APA", 77, 161, 14, 39, 63, 160, 14) // APA-load
	place("APA", 93, 177, 17, 23, 26, 176, 17) // APA-fuel
	place("LB", 62, 177, 16, 23, 45, 176, 16)  // LB-eng
	// Use the intact Apache label. The last two LB donor rows were
	// overwritten by the adjacent load gauge in the intermediate bank.
	place("APA", 267, 144, 23, 14, 39, 160, 23)
	place("LB", 243, 133, 35, 27, 285, 172, 35) // LB-alt
	place("LB", 94, 113, 28, 18, 99, 116, 28)   // LB-nav
	place("LB", 125, 112, 74, 20, 128, 111, 74) // LB-stat
	// Stop above the donor instrument's bottom border. Continue the
	// panel between the housings, using the adjacent recessed rim inks.
	place("LB", 10, 170, 14, 28, 23, 147, 14) // LB-warn
	for x := 23; x <= 36; x++ {
		art.Pixels[175*320+x] = art.Pixels[176*320+x]
	}
	for y := 160; y <= 173; y++ {
		edge := art.Pixels[y*320+38]
		art.Pixels[y*320+39] = edge
		art.Pixels[y*320+61] = edge
		art.Pixels[y*320+36] = edge
	}
	place("LB", 304, 153, 9, 17, 13, 159, 9)     // LB-lamps
	place("LB", 281, 162, 20, 7, 102, 108, 20)   // LB-hdN
	place("LB", 201, 111, 50, 21, 203, 113, 50)  // LB-grid
	place("APA", 74, 129, 17, 11, 4, 183, 17)    // APA-stripes
	place("KIA", 136, 157, 32, 25, 253, 174, 32) // KIA-asi
	place("APA", 22, 185, 40, 15, 38, 143, 39)   // APA-row
	place("COB", 147, 102, 34, 28, 263, 143, 34) // COB-att
	place("LB", 170, 145, 62, 43, 180, 144, 62)  // LB-plainR
	place("LB", 89, 145, 62, 43, 88, 144, 62)    // LB-plainL
	// The Apache donor includes a bezel in its last column and row.
	// Concept 5 supplies its own bezel outside the aperture.
	for _, left := range []int{88, 180} {
		for y := 144; y <= 186; y++ {
			row := art.Pixels[y*320+left : y*320+left+62]
			row[61] = row[60]
			if y == 186 {
				copy(row, art.Pixels[(y-1)*320+left:])
			}
		}
	}
	// Only the three upper lamp corner pixels tuck behind the Apache rim.
	for _, k := range []int{159*320 + 13, 159*320 + 14, 160*320 + 13} {
		art.Pixels[k] = apa.Pixels[k]
	}
	// Native CPIT origins, including the independent warning and defence lamps.
	d := a.Definitions["APA"]
	// The donor horizon masks ink 50. Apache's ink 53 leaves it static.
	d.fullAperture = true
	d.SpanReplacement = a.Definitions["COB"].SpanReplacement
	d.Parameters = [74]int16{
		227, 121, 127, 115, 130, 114, 69, 166, 27, 31, 178, 21, 50, 178, 55, 178,
		302, 184, -1, -1, 268, 186, -1, -1, -1, -1, -1, -1, 102, 108,
		101, 121, 124, 124, 112, 121, 102, 125, 280, 158,
		118, 165, 88, 144, 149, 186, 210, 165, 180, 144, 241, 186,
		160, 134, 25, 166, 25, 158, 25, 150, 14, 168, 14, 160,
		148, 100, 159, 100, 64, 160, 50, 160, 50, 168,
	}
	b := *a
	b.Longbow = nil
	b.Images, b.Definitions = maps.Clone(a.Images), maps.Clone(a.Definitions)
	b.Images[key], b.Definitions["APA"] = art, d
	// Page 5 uses the common rectangular MFD markers and contact plots.
	a.Longbow = &b
}
