package menus

import (
	"image"
	"image/color"
	"math"
	"time"
)

const (
	longCrashDuration = 3500 * time.Millisecond
	amigaWreckFade    = 650 * time.Millisecond
)

// The seven DOS picture boundaries (AGA.9a dos-timeline.csv) are scaled
// proportionally from 5.13653 s to Matt's approved 3.5 s presentation.
var roughCrashEnds = [...]time.Duration{
	388892 * time.Microsecond, 787501 * time.Microsecond, 1195833 * time.Microsecond,
	1633335 * time.Microsecond, 2109725 * time.Microsecond, 2663889 * time.Microsecond,
	longCrashDuration,
}

type crashPresentation struct {
	hardware bool // presentation provenance only
	kind     string
	amiga    bool
	elapsed  time.Duration
	frames   [len(roughCrashEnds)]*image.RGBA
	// VCR controls are redrawn above the retained indexed scene on every poll.
	viewer [len(roughCrashEnds)]struct {
		pixels  []byte
		palette color.Palette
	}
	// Indexed crash pictures for the existing point dialog's palette remap.
	pointFrames    [len(roughCrashEnds)]crashPointFrame
	deferredResult bool
	audio          crashSceneAudio
}

type crashPointFrame struct {
	pixels  []byte
	palette color.Palette
}

func (p *crashPresentation) duration() time.Duration {
	if p.kind == "rough-contact" || p.amiga {
		return longCrashDuration
	}
	return 741940 * time.Microsecond
}

func (p *crashPresentation) finished() bool { return p.elapsed >= p.duration() }

func (p *crashPresentation) stage() int {
	if p.kind == "rough-contact" {
		for i, end := range roughCrashEnds {
			if p.elapsed < end {
				return i
			}
		}
		return len(roughCrashEnds) - 1
	}
	return 0
}

func (c *FrontEnd) crashOwner() *FrontEnd {
	switch c.Screen {
	case ScreenScene, ScreenCrash:
		return c
	case ScreenReplay:
		if v := c.Viewer; v != nil && v.Playback != nil {
			return v.Playback.Engine
		}
	}
	return nil
}

func (c *FrontEnd) beginCrashPresentation(amiga bool) {
	if c.crash != nil || c.Screen != ScreenScene || c.Rendering == nil || c.Rendering.Flight == nil {
		return
	}
	r := c.Rendering.Flight
	if !r.RequireTerminalAck || r.State == nil || r.State.Terminal == nil || r.TerminalPresentation.Frames != 1 || r.TerminalPresentation.Completed {
		return
	}
	kind := r.State.Terminal.Kind
	if kind == "rough-contact" || kind == "hard-landing" {
		c.crash = &crashPresentation{kind: kind, amiga: amiga}
	}
}

// Advance only the visible clock. The authoritative flight already owns every
// RNG draw, EndSortie and proposal operation. No elapsed time goes back to it.
func (c *FrontEnd) advanceCrashClock(seconds float64) error {
	owner := c.crashOwner()
	if owner == nil || owner.crash == nil || seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return nil
	}
	q := owner.crash
	if (q.frames[0] == nil && q.viewer[0].pixels == nil) || c.Screen == ScreenReplay && c.Viewer.Stopped {
		return nil
	}
	if p := owner.Rendering; p != nil && p.Flight != nil && !p.Flight.TerminalPresentation.Completed && (p.Paused || p.Flight.Paused) {
		return nil
	}
	q.elapsed += time.Duration(math.Round(math.Min(seconds, (q.duration()-q.elapsed).Seconds()) * float64(time.Second)))
	if q.finished() && c.Screen == ScreenCrash {
		c.finishCrashAudio()
		c.crash = nil
		if q.deferredResult {
			c.Screen = ScreenScene
			return c.finishSortieResult()
		}
		return c.enterSortieDebrief()
	}
	return nil
}

// Capture each reached, submitted picture once. The last countdown visit exits
// through the original longjmp and does not submit another visible picture.
func (q *crashPresentation) capture(index int, src *image.RGBA) {
	if index < 0 || index >= len(q.frames) || q.frames[index] != nil {
		return
	}
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	q.frames[index] = dst
}

func (q *crashPresentation) draw(reuse *image.RGBA) *image.RGBA {
	i := q.stage()
	for i > 0 && q.frames[i] == nil {
		i--
	}
	src := q.frames[i]
	if src == nil {
		return nil
	}
	if reuse == nil || reuse.Bounds() != src.Bounds() {
		reuse = image.NewRGBA(src.Bounds())
	}
	copy(reuse.Pix, src.Pix)
	q.fadeWreck(reuse)
	return reuse
}

func (q *crashPresentation) fadeWreck(dst *image.RGBA) {
	// Fade the sole reached Amiga hard-landing image at the end of its hold.
	remaining := q.duration() - q.elapsed
	if q.kind == "hard-landing" && q.amiga && remaining < amigaWreckFade {
		gain := int(remaining * 256 / amigaWreckFade)
		for y := 0; y < dst.Rect.Dy(); y++ {
			row := dst.Pix[y*dst.Stride : y*dst.Stride+dst.Rect.Dx()*4]
			for j := 0; j < len(row); j += 4 {
				for k := j; k < j+3; k++ {
					row[k] = uint8(int(row[k]) * gain >> 8)
				}
			}
		}
	}
}
