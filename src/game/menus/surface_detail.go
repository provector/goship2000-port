package menus

import (
	"fmt"
	"gunship2000-assets/game/configuration"
	"slices"
)

var checkerModes = []string{"Original", "On", "Off"}
var waterModes = []string{"Original", "Pattern", "Sunlit"}

type surfacePreview struct {
	ground, water configuration.SurfaceTuning
	original      bool // deliberately excluded from the saved document
}

func surfaceDefaults(water, enabled bool) configuration.SurfaceTuning {
	ground, sea := configuration.ModernSurfaces()
	if water {
		if !enabled {
			sea.Mode = "Original"
		}
		return sea
	}
	ground.Disabled = !enabled
	return ground
}
func surfaceStart(c configuration.Config, enabled bool) surfacePreview {
	resolve := func(v configuration.SurfaceTuning, water bool, modes []string) configuration.SurfaceTuning {
		if !slices.Contains(modes, v.Mode) {
			return surfaceDefaults(water, enabled)
		}
		limit := func(x, maxValue int) int {
			if x == 0 {
				return 0
			}
			return max(25, min(maxValue, x/5*5))
		}
		v.Altitude = limit(v.Altitude, 400)
		v.Range = limit(v.Range, 500)
		v.Percent = min(200, max(0, v.Percent/5*5))
		return v
	}
	return surfacePreview{ground: resolve(c.GroundDetail, false, checkerModes), water: resolve(c.WaterDetail, true, waterModes)}
}

func stepLimit(value, maximum, d int) int {
	if value == 0 {
		if d < 0 {
			return maximum
		}
		return 0
	}
	if value == maximum && d > 0 {
		return 0
	}
	return max(25, min(maximum, value+d*5))
}

func (g *graphicsOptions) surfacePage() bool { return g.page == debugGround || g.page == debugWater }
func (g *graphicsOptions) adjustSurface(d int) {
	water := g.page == debugWater
	v := &g.ground
	if water {
		v = &g.water
	}
	switch g.row {
	case 0:
		if water {
			v.Mode = cycleText(waterModes, v.Mode, d)
		} else {
			v.Disabled = !v.Disabled
		}
	case 1:
		v.Altitude = stepLimit(v.Altitude, 400, d)
	case 2:
		v.Range = stepLimit(v.Range, 500, d)
	case 3:
		v.Percent = min(200, max(0, v.Percent+5*d))
	case 4:
		if water {
			v.Motion = !v.Motion
		} else {
			v.Mode = cycleText(checkerModes, v.Mode, d)
		}
	case 5:
		if water {
			g.originalSurface()
		} else {
			v.Slopes = !v.Slopes
		}
	case 6:
		if !water {
			g.originalSurface()
		}
	}
}
func (g *graphicsOptions) originalSurface() { g.surfacePreview.original = !g.surfacePreview.original }

func (g *graphicsOptions) surfaceRows() ([]string, []string, []int) {
	on := func(b bool) string {
		if b {
			return "On"
		}
		return "Off"
	}
	v := g.ground
	labels := []string{"GROUND DETAIL", "ALTITUDE LIMIT", "GROUND RANGE", "CONTRAST", "GROUND CHECKERBOARDS", "HILLS & SLOPES"}
	if g.page == debugWater {
		v = g.water
		labels = []string{"WATER DETAIL", "ALTITUDE LIMIT", "RENDERING RANGE", "INTENSITY", "WIND MOTION"}
	}
	limit := func(n, m int, unit string) (string, int) {
		if n == 0 {
			return "Infinite", 100
		}
		return fmt.Sprintf("%d %s", n, unit), (n - 25) * 100 / (m - 25)
	}
	alt, a := limit(v.Altitude, 400, "ft")
	dist, b := limit(v.Range, 500, "m")
	values := []string{on(!v.Disabled), alt, dist, fmt.Sprintf("%d%%", v.Percent)}
	if g.page == debugWater {
		values[0] = v.Mode
		values = append(values, on(v.Motion))
	} else {
		values = append(values, v.Mode, on(v.Slopes))
	}
	preview := "Configured"
	if g.surfacePreview.original {
		preview = "Original"
	}
	labels = append(labels, "SURFACE PREVIEW", "RESET DEFAULTS")
	values = append(values, preview, "ENTER")
	bars := []int{-1, a, b, v.Percent / 2, -1, -1, -1, -1}
	return labels, values, bars[:len(labels)]
}
