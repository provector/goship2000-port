package menus

import (
	"fmt"
	"gunship2000-assets/game/configuration"
)

const portPage = 4

func graphicsChord(alt, ctrl, shift bool) int {
	switch {
	case alt && ctrl && shift:
		return debugRoot
	case !alt && ctrl && !shift:
		return portPage
	case alt && !ctrl && !shift:
		return 0
	}
	return -1
}

type portDraft struct {
	start, edit    configuration.Config
	active, preset bool
}

func (g *graphicsOptions) beginPort(o *WindowOptions) {
	c := o.Port
	c.Runtime, c.GPU = o.Runtime, o.GPU
	c.ModernLongbow, c.ModernVisibility, c.SimplifiedFields, c.Atmosphere = o.FrontEnd.ModernLongbow, o.FrontEnd.ModernVisibility, o.FrontEnd.SimplifiedFields, o.FrontEnd.Atmosphere
	if _, p := graphicsScene(o.FrontEnd); p != nil {
		g.initialVisibility = p.visibility
	}
	g.portDraft = portDraft{start: c, edit: c, active: true}
}
func label(v bool) string {
	if v {
		return "Modern"
	}
	return "Original"
}
func (g *graphicsOptions) portRows() ([]string, []string, []int) {
	c := &g.edit
	speed := c.Runtime.GPSSpeed()
	names := map[string]string{"custom": "Custom", "original": "Original", "modern": "Modern"}
	return []string{"GAME PRESET", "GRAPHICS PRESET", "GPS CURSOR SPEED", "VISIBILITY", "LONGBOW COCKPIT", "CAREER END", "AVOIDANCE*", "COPY PROTECTION*"},
		[]string{names[c.PortPreset()], names[c.GraphicsPreset()], fmt.Sprint(speed), label(c.ModernVisibility), label(c.ModernLongbow), label(c.CareerEndPresentation == configuration.CareerEndPort), label(c.Runtime.AvoidancePolicy == configuration.AvoidanceCorrected), label(!c.LegacyCopyProtection)},
		[]int{-1, -1, (speed - 1) * 100 / 15, -1, -1, -1, -1, -1}
}
func (g *graphicsOptions) portAdjust(d int) {
	c := &g.edit
	switch g.row {
	case 0, 1:
		if g.row == 0 {
			name := cycleText([]string{"original", "modern"}, c.PortPreset(), d)
			_ = c.ApplyGamePreset(name)
		} else {
			_ = c.ApplyGraphicsPreset(cycleText([]string{"original", "modern", "custom"}, c.GraphicsPreset(), d))
		}
		g.preset = true
		view := surfaceStart(*c, true)
		g.ground, g.water = view.ground, view.water
		g.choseRenderer = true
		g.chosePattern = true
		g.air = c.Atmosphere
		g.gpu = c.GPU
	case 2:
		c.Runtime.SetGPSSpeed(c.Runtime.GPSSpeed() + d)
	case 3:
		c.ModernVisibility = !c.ModernVisibility
	case 4:
		c.ModernLongbow = !c.ModernLongbow
	case 5:
		if c.CareerEndPresentation == configuration.CareerEndOriginal {
			c.CareerEndPresentation = configuration.CareerEndPort
		} else {
			c.CareerEndPresentation = configuration.CareerEndOriginal
		}
	case 6:
		if c.Runtime.AvoidancePolicy == configuration.AvoidanceCorrected {
			c.Runtime.AvoidancePolicy = configuration.AvoidanceLegacy
		} else {
			c.Runtime.AvoidancePolicy = configuration.AvoidanceCorrected
		}
	case 7:
		c.LegacyCopyProtection = !c.LegacyCopyProtection
	}
	g.draft.runtime = c.Runtime
}
func (g *graphicsOptions) previewPort(c *FrontEnd) {
	if !g.active {
		return
	}
	v := g.edit
	engine, p := graphicsScene(c)
	if p == nil {
		return
	}
	for _, f := range []*FrontEnd{c, engine} {
		f.ModernLongbow = v.ModernLongbow
		f.ModernVisibility = v.ModernVisibility
		f.SimplifiedFields = v.SimplifiedFields
	}
	p.modernLongbow = v.ModernLongbow
	p.modernAir = v.ModernVisibility
	if v.ModernVisibility != g.start.ModernVisibility {
		if v.ModernVisibility {
			p.visibility = p.flightDescription
		} else {
			p.visibility = 0
		}
	} else {
		p.visibility = g.initialVisibility
	}
	p.Dirty = true
}
