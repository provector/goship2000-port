//go:build !headless

package menus

import (
	"fmt"
	"gunship2000-assets/game/cockpit"
	gl "gunship2000-assets/game/glterrain"
	"gunship2000-assets/game/render3d"
)

// The window owns the two attachments. The panel borrows the same published
// model streams and resident meshes after the primary submission completes.
func (w *worldDisplay) compose(c *FrontEnd, s render3d.Scene, in cockpit.Inputs, pattern int) error {
	p := c.Rendering
	a := p.panelAssets(c.Office.Assets.Cockpit, in)
	l := s.Layout()
	layer := &w.layer
	layer.Panel = nil
	layer.Top, layer.Height = l.Top, l.PictureHeight
	layer.Prompt = 0
	layer.Weather = !w.mainPass.HideRain && s.WeatherCoverage(layer.Pixels[401*320:])
	if layer.Weather {
		if len(p.Renderer.Assets.WeatherRemap) != 256 {
			return fmt.Errorf("missing weather remap")
		}
		copy(layer.Pixels[601*320:], p.Renderer.Assets.WeatherRemap)
	}
	finish := func(dst []byte) error {
		if w.options != nil {
			if err := w.options.drawPanel(c, dst, 1); err != nil {
				return err
			}
		}
		copy(layer.Pixels[128000:], a.ScenePresentation.ConfirmationRemap)
		w.target.Compose(layer)
		return nil
	}
	dst := cockpit.Layer(layer.Pixels[:])
	if w.framed(p) {
		layer.Shift = 0
		if err := w.viewer.viewerLayer(w.pointer)(dst); err != nil {
			return err
		}
		return finish(dst)
	}
	if err := cockpit.Compose(dst, a, in); err != nil {
		return err
	}
	submit := func(scene render3d.Scene, models []render3d.ModelPreview) error {
		b := scene.View.Bounds
		x, y := l.X[b.Left], l.Y[b.Top]
		width, height := l.X[b.Right+1]-x, l.Y[b.Bottom+1]-y
		if w.panel == nil || int(w.panel.W) != width || int(w.panel.H) != height {
			next, e := w.device.Target(width, height)
			if e != nil {
				return e
			}
			if w.panel != nil {
				w.panel.Close()
			}
			w.panel = next
		}
		batch := w.terrain.Panel(scene, models, p.Renderer, &p.Visual)
		w.secondaryPass = batch
		batch.Simplified = w.mainPass.Simplified
		applyPattern(&batch, c, pattern, p.Visual.Phase)
		w.panel.Draw(batch, 0)
		layer.Left, layer.Bottom = x, l.Height-y-height
		layer.Panel = w.panel
		cockpit.CoverPanel(dst, cockpit.Rect{Left: b.Left, Top: b.Top, Right: b.Right, Bottom: b.Bottom})
		return nil
	}
	if e := p.renderPanel(dst, in, a, s, true, submit); e != nil {
		return e
	}
	if e := p.composeAfterTargetOverlays(dst, in, a); e != nil {
		return e
	}
	shift := int(byte(p.playerShake.rows))
	if t := &p.Flight.TerminalPresentation; t.Active {
		for _, v := range t.pixels {
			cockpit.PutLogical(dst, int(v.index), v.colour)
		}
		shift = t.DisplayStartRows
	}
	layer.Shift = l.Y[min(200, max(0, shift))] - l.Top
	if c.flightTextVisible() {
		c.composeFlightTextAtScale(dst, 1)
	}
	if c.sceneConfirmationPresented() {
		m := a.ScenePresentation.Quit
		if c.sceneEndConfirmation {
			m = a.ScenePresentation.End
		}
		layer.Prompt = int(m.Background)
		if e := cockpit.DrawSceneConfirmation(dst, a, c.sceneEndConfirmation); e != nil {
			return e
		}
	}
	if w.viewer != nil && w.viewer.Viewer.Demo && p.Flight.State.Terminal == nil && !p.Flight.TerminalPresentation.Active {
		w.viewer.drawReplayDemo(dst, 1)
	}
	if w.point != nil {
		busy := ""
		if w.point.busy {
			busy = "Saving..."
			if w.point.loading {
				busy = "Loading..."
				// Preserve the unmodified composition for the pre-load fade.
				copy(layer.Pixels[128000:], a.ScenePresentation.ConfirmationRemap)
				w.point.beforeGL = new(gl.Layer)
				*w.point.beforeGL = *layer
			}
		}
		if _, e := a.DrawPointMenu(dst, c.pointDialogLines(w.point.loading), busy, 1); e != nil {
			return e
		}
	}
	return finish(dst)
}

func (w *worldDisplay) framed(p *RenderingPreview) bool {
	return w.viewer != nil && !w.viewer.Viewer.Demo && !p.Flight.TerminalPresentation.Active
}
