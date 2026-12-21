package cockpit

import (
	"fmt"
	"gunship2000-assets/internal/distance"
)

// DrawGraphicsMenu uses the pause panel's destination remap and variable-width HUD font.
func (a *Assets) DrawGraphicsMenu(dst []byte, labels, values []string, selected, scale int, grids distance.Settings, levels ...int) error {
	top := distance.Extreme
	if len(levels) > 0 {
		top = levels[0]
	}
	return a.graphicsPanel(dst, "", labels, values, nil, selected, scale, grids, top)
}
func (a *Assets) DrawGraphicsDebug(dst []byte, title string, labels, values []string, sliders []int, selected, scale int) error {
	return a.graphicsPanel(dst, title, labels, values, sliders, selected, scale, distance.Settings{}, 10)
}
func (a *Assets) graphicsPanel(dst []byte, title string, labels, values []string, sliders []int, selected, scale int, grids distance.Settings, top int) error {
	if len(a.ScenePresentation.ConfirmationRemap) != 256 {
		return fmt.Errorf("pause palette unavailable")
	}
	return LogicalPass(dst, scale, func(p []byte) error {
		for y := 40; y <= 156; y++ {
			for x := 23; x <= 296; x++ {
				at := 320*y + x
				RemapLogical(p, at, a.ScenePresentation.ConfirmationRemap, 0xe8)
			}
		}
		rowY := func(i int) int { return 45 + i*11 }
		if title != "" {
			width, e := a.textWidth(title, 2)
			if e != nil {
				return e
			}
			if e = a.Text(p, title, 160-width/2, 43, 15, 0x12, Full); e != nil {
				return e
			}
			rowY = func(i int) int { return 55 + i*11 }
			if len(labels) > 7 {
				rowY = func(i int) int { return 55 + i*10 }
			}
		}
		for i, label := range labels {
			w, e := a.textWidth(label, 2)
			if e != nil {
				return e
			}
			color := byte(0x1b)
			if i == selected {
				color = 15
				if e = a.Text(p, ">", 30, rowY(i), color, 0x12, Full); e != nil {
					return e
				}
			}
			if e = a.Text(p, label, 146-w, rowY(i), color, 0x12, Full); e != nil {
				return e
			}
			if sliders != nil && sliders[i] >= 0 {
				y := rowY(i)
				if e = a.Text(p, ":", 146, y, color, 0x12, Full); e != nil {
					return e
				}
				drawDistanceBar(p, 156, y, (sliders[i]+5)/10, 10, color, 10)
				e = a.Text(p, values[i], 221, y, color, 0x12, Full)
			} else if title == "" && (i == 5 || i == 6) {
				level, limit := grids.Terrain, top
				if i == 6 {
					level, limit = grids.Objects, grids.Terrain
				}
				y := 45 + i*11
				if e = a.Text(p, ":", 146, y, color, 0x12, Full); e != nil {
					return e
				}
				drawDistanceBar(p, 150, y, level, limit, color, top)
				e = a.Text(p, values[i], 154+8*distance.Extreme, y, color, 0x12, Full)
			} else {
				e = a.Text(p, ": <"+values[i]+">", 146, rowY(i), color, 0x12, Full)
			}
			if e != nil {
				return e
			}
		}
		for i, msg := range []string{"UP/DOWN: SELECT   LEFT/RIGHT: CHANGE", "ENTER: SAVE   ESC: CANCEL"} {
			w, e := a.textWidth(msg, 2)
			if e != nil {
				return e
			}
			if e = a.Text(p, msg, 146-w/2, 137+i*10, 15, 0x12, Full); e != nil {
				return e
			}
		}
		return nil
	})
}

// The six-pixel HUD font lacks block glyphs. Draw in logical coordinates
// with solid, dotted and unavailable segments on the same dark backing.
func drawDistanceBar(p []byte, x, y, level, limit int, ink byte, levels ...int) {
	top := distance.Extreme
	if len(levels) > 0 {
		top = levels[0]
	}
	step := 64 / top
	for i := 0; i < top; i++ {
		for dy := 0; dy < 6; dy++ {
			for dx := 0; dx < step; dx++ {
				c := byte(0)
				if dx < step-2 && (i < level || (i < limit && (dx+dy)%3 == 0) || (i >= limit && dy == 3)) {
					c = ink
				}
				PutLogical(p, 320*(y+dy)+x+step*i+dx, c)
			}
		}
	}
}
