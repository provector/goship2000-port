package menus

import (
	"crypto/sha256"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/replay"
	"gunship2000-assets/game/state"
	"math/rand"
)

// The briefing view is replaced with the mission. SetPaper always consumes
// its historical effect draw, even when Intel repeats a retained phrase.
type intelVisibility struct {
	modern, shown, software bool
	seed                    *int64
	resolved                bool
	category                uint16
	draw                    int
}

// A separate copy of the briefing stream models opening Intel immediately
// after loadout. Commander animation, idle time and revisits cannot change
// the result. SetPaper still consumes exactly the old UI draw on every visit.
func (v *BriefingView) resolveVisibility() {
	i := &v.intel
	if i.shown || i.resolved || i.seed == nil {
		return
	}
	i.category = v.Mission.Conditions.Flags & 256
	if v.Mission.Inputs.MissionType == state.MissionCampaign && v.Mission.ObjectHash != "" {
		// A resumed campaign can supply a different preparation seed.
		i.draw = int(weatherRoll(v.Mission, ^uint64(0)) % 2)
	} else {
		r := rand.New(rand.NewSource(*i.seed))
		r.Intn(11)    // initial commander repeat
		for range 2 { // entry and return from loadout
			if r.Intn(5) == 2 {
				r.Intn(9)
			}
		}
		i.draw = r.Intn(2)
	}
	i.resolved = true
}

func (v *BriefingView) presentVisibility() int {
	i := &v.intel
	if v.page != 1 || !i.modern && i.software {
		return v.visibilityDraw
	}
	if !i.shown {
		if !i.software {
			v.resolveVisibility()
		}
		if !i.resolved {
			if !i.modern {
				return v.visibilityDraw
			}
			i.category = v.Mission.Conditions.Flags & 256
			i.draw = v.visibilityDraw
		}
		i.shown = true
	}
	return i.draw
}

func (i intelVisibility) description(flags uint16) render3d.Visibility {
	if (!i.shown && !i.resolved) || i.category != flags&256 {
		return render3d.UnknownVisibility
	}
	if i.category != 0 {
		return [2]render3d.Visibility{render3d.Poor, render3d.Limited}[i.draw]
	}
	return [2]render3d.Visibility{render3d.Good, render3d.Excellent}[i.draw]
}

// Software keeps its original Intel-dependent admission. The GL descriptor
// also exists when the pilot went straight to flight.
func (c *FrontEnd) launchVisibility(final *FinalPreflightConfiguration, flags uint16) render3d.Visibility {
	if !c.ModernVisibility || final.Settings.Visibility != 1 || c.Mission == nil || c.Mission.View == nil || c.Mission.View.Mission != final.Mission {
		return 0
	}
	i := c.Mission.View.intel
	if !i.shown || !i.modern || i.category != final.Mission.Conditions.Flags&256 {
		return 0
	}
	return i.description(flags)
}

func (c *FrontEnd) flightVisibility(final *FinalPreflightConfiguration, flags uint16) render3d.Visibility {
	if final.Settings.Visibility != 1 || c.Mission == nil || c.Mission.View == nil || c.Mission.View.Mission != final.Mission || (flags^final.Mission.Conditions.Flags)&256 != 0 {
		return 0
	}
	v := c.Mission.View
	v.resolveVisibility()
	return v.intel.description(flags)
}

func (p *RenderingPreview) descriptor() render3d.Visibility {
	if p.visibility.Attenuates() {
		return p.visibility
	}
	return p.flightDescription
}

// A historical category is enough to recover the Limited display fade.
// It never enters the descriptor used for automatic effect eligibility.
func (p *RenderingPreview) glAtmosphere() render3d.Visibility {
	if v := p.effectiveVisibility(); v.Attenuates() {
		return v
	}
	if !p.modernAir {
		return 0
	}
	if v := p.descriptor(); v.Attenuates() {
		return v
	}
	if p.Initialized != nil && p.Initialized.Switches&256 != 0 {
		return render3d.Limited
	}
	return 0
}

func (p *RenderingPreview) glVisibility(mode string) render3d.Visibility {
	if p.modernAir && p.generatedMode(mode) && (p.atmosphere.Force == "" || p.atmosphere.Force == "Automatic") {
		return p.forecast.visibility
	}
	return p.glAtmosphere()
}

type filmDescription struct{ software, flight render3d.Visibility }

// Limited to this running host. Neither the recorded launch nor any
// checkpoint, replay digest or career file is extended with UI metadata.
type filmVisibilityKey struct {
	id     string
	launch [32]byte
}

func visibilityKey(f *replay.Film) filmVisibilityKey {
	return filmVisibilityKey{f.Header.ID, sha256.Sum256(f.Launch)}
}
func (c *FrontEnd) rememberVisibility(f *replay.Film, v filmDescription) {
	if v == (filmDescription{}) {
		return
	}
	if c.filmVisibility == nil {
		c.filmVisibility = make(map[filmVisibilityKey]filmDescription)
	}
	c.filmVisibility[visibilityKey(f)] = v
}
func (c *FrontEnd) restoreVisibility(q *FilmPlayback) {
	if p := q.Preview(); p != nil {
		p.atmosphere = c.Atmosphere
		p.modernLongbow = c.ModernLongbow
		p.modernAir = c.ModernVisibility
		if q.Film != nil {
			rec := c.filmVisibility[visibilityKey(q.Film)]
			p.flightDescription = rec.flight
			if c.ModernVisibility {
				p.visibility = rec.software
			}
		}
	}
}
