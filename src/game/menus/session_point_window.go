//go:build !headless

package menus

import (
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	gl "gunship2000-assets/game/glterrain"
	sound "gunship2000-assets/game/sounds"
	"gunship2000-assets/internal/rasterlayout"
	"image"
	"image/draw"
	"slices"
	"time"
)

const pointFade = 150 * time.Millisecond

type pointWindow struct {
	beforeGL                *gl.Layer
	open, loading, restored bool
	busy, presented         bool

	image, before *image.RGBA
	transition    time.Time
	fadeIn        bool
}

// Claim the chord even when a snapshot is unavailable (GPS, Outfit, replay).
// A released Alt must not turn the still-held L or a buffered character into
// a Land/Loadout action.
func (g *graphicsWindow) takePointShortcut(keys []int32, alt bool) ([]int32, pointAction) {
	if !alt {
		return keys, noPointAction
	}
	action := noPointAction
	keys = slices.DeleteFunc(keys, func(key int32) bool {
		var requested pointAction
		switch key {
		case rl.KeyK:
			requested = saveMissionPoint
		case rl.KeyL:
			requested = loadMissionPoint
		default:
			return false
		}
		if g.consumed == nil {
			g.consumed = make(map[int32]bool)
		}
		g.consumed[key] = true
		if action == noPointAction {
			action = requested
		}
		return true
	})
	return keys, action
}

func (s *pointWindow) input(c *FrontEnd, keys []int32, requested pointAction, closing bool, graphics *graphicsWindow) (bool, string) {
	now := time.Now()
	if s.fadeIn {
		if now.Sub(s.transition) >= pointFade {
			if s.before != nil || s.beforeGL != nil {
				s.before = nil
				s.beforeGL = nil
				s.transition = now
			} else {
				*s = pointWindow{}
				graphics.consumeHeldPointKeys()
			}
		}
		return true, ""
	}
	if !s.open {
		if closing || graphics.menu != nil || requested == noPointAction || !c.pointDialogAvailable(requested) {
			return false, ""
		}
		s.open = true
		s.loading = requested == loadMissionPoint
		return true, ""
	}
	if closing || slices.Contains(keys, int32(rl.KeyEscape)) {
		*s = pointWindow{}
		graphics.consumeHeldPointKeys()
		return true, ""
	}
	if !s.busy {
		if slices.Contains(keys, int32(rl.KeyEnter)) || slices.Contains(keys, int32(rl.KeyKpEnter)) {
			if c != nil && (s.loading && !c.canLoadPoint() || !s.loading && c.Mission.remainingSaves == 0) {
				*s = pointWindow{}
				graphics.consumeHeldPointKeys()
				return true, ""
			}
			s.busy, s.image = true, nil
		}
		return true, ""
	}
	// EndDrawing acknowledges the busy panel before copying the mission.
	if !s.presented {
		return true, ""
	}
	var e error
	if s.loading {
		e = c.loadPoint()
	} else {
		e = c.savePoint()
	}
	if e != nil {
		return s.fail(graphics, e)
	}
	if s.loading {
		*s = pointWindow{beforeGL: s.beforeGL, before: s.before, transition: time.Now(), fadeIn: true, restored: true}
	} else {
		*s = pointWindow{}
	}
	graphics.consumeHeldPointKeys()
	return true, ""
}

func (s *pointWindow) fail(graphics *graphicsWindow, e error) (bool, string) {
	*s = pointWindow{}
	graphics.consumeHeldPointKeys()
	return true, fmt.Sprintf("Mission point unavailable: %v", e)
}

func (s *pointWindow) markPresented() {
	if s.open && s.busy {
		s.presented = true
	}
}

func (s *pointWindow) alpha() uint8 {
	if !s.fadeIn {
		return 0
	}
	phase := min(1.0, time.Since(s.transition).Seconds()/pointFade.Seconds())
	if s.before != nil || s.beforeGL != nil {
		return uint8(255 * phase)
	}
	return uint8(255 * (1 - phase))
}

func (s *pointWindow) compose(c *FrontEnd) (*image.RGBA, error) {
	if s.image != nil {
		return s.image, nil
	}
	var pixels []byte
	palette := c.CurrentPalette()
	crash := c.crashLoadWindow()
	if crash {
		i := c.crash.stage()
		for i > 0 && c.crash.pointFrames[i].pixels == nil {
			i--
		}
		frame := c.crash.pointFrames[i]
		pixels, palette = slices.Clone(frame.pixels), frame.palette
		if c.crash.hardware && pixels == nil {
			// The dialog replaces the complete rectangle over the held RGBA scene.
			// Do not invoke the software world renderer to construct its backing.
			pixels = make([]byte, c.Rendering.Scene.TargetPixels())
			palette = c.Rendering.displayColours()
		}
	}
	if pixels == nil {
		pixels = c.renderingFrame()
		palette = c.CurrentPalette()
	}
	if e := c.Rendering.Error; e != nil {
		return nil, e
	}
	lines := c.pointDialogLines(s.loading)
	if s.loading && s.busy && s.before == nil {
		before, e := indexedFrameRGBAInto(pixels, palette, nil)
		if e != nil {
			return nil, e
		}
		c.applySkyPresentation(before, pixels)
		s.before = before
	}
	busy := ""
	if s.busy {
		busy = "Saving..."
		if s.loading {
			busy = "Loading..."
		}
	}
	panel, err := c.Office.Assets.Cockpit.DrawPointMenu(pixels, lines, busy, c.Rendering.Scene.Scale())
	if err != nil {
		return nil, err
	}
	if crash {
		// The crash fades its scene palette. Keep the existing dialog inks
		// readable, applying the unfaded cockpit palette within the panel only.
		base, err := c.RenderRGBA(false)
		if err != nil {
			return nil, err
		}
		ui, err := indexedFrameRGBAInto(pixels, c.Rendering.displayColours(), nil)
		if err != nil {
			return nil, err
		}
		layout := rasterlayout.FromPixels(len(pixels))
		rect := image.Rect(layout.X[panel.Left], layout.Y[panel.Top], layout.X[panel.Right+1], layout.Y[panel.Bottom+1])
		draw.Draw(base, rect, ui, rect.Min, draw.Src)
		s.image = base
		return base, nil
	}
	img, e := indexedFrameRGBAInto(pixels, palette, nil)
	if e != nil {
		return nil, e
	}
	c.applySkyPresentation(img, pixels)
	s.image = img
	return img, nil
}

// Drop audio belonging to the abandoned continuation once, at successful handover.
func (s *pointWindow) syncRestoredAudio(audio *sound.AudioPlayer, pitch uint16) {
	if !s.restored {
		return
	}
	s.restored = false
	if audio != nil {
		audio.RestoreFlightEffects(pitch)
	}
}
