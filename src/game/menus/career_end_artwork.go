package menus

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"sync"

	"gunship2000-assets/game/configuration"
	"gunship2000-assets/internal/assets"
)

var pentagonArtwork = sync.OnceValue(func() image.Image {
	return decodeCareerArtwork(assets.RetirementRankImage)
})

var fortRuckerArtwork = sync.OnceValue(func() image.Image {
	return decodeCareerArtwork(assets.RetirementServiceImage)
})

func decodeCareerArtwork(name string) image.Image {
	data, err := assets.ReadCareerArtwork(name)
	if err != nil {
		return nil
	}
	art, err := png.Decode(bytes.NewReader(data))
	if err != nil || art.Bounds() != image.Rect(0, 0, 320, 200) {
		return nil
	}
	return art
}

func (c *FrontEnd) careerEndArtwork() image.Image {
	v := c.Debrief
	if c.CareerEndPresentation == configuration.CareerEndOriginal || c.Screen != ScreenDebrief || v == nil || v.Page != "feedback" {
		return nil
	}
	switch v.feedbackRetirement() {
	case "rank":
		return pentagonArtwork()
	case "service":
		return fortRuckerArtwork()
	default:
		return nil
	}
}

func (c *FrontEnd) careerEndFrame(art image.Image, dst *image.RGBA) *image.RGBA {
	bounds := art.Bounds()
	if dst == nil || dst.Bounds() != bounds {
		dst = image.NewRGBA(bounds)
	}
	draw.Draw(dst, bounds, art, bounds.Min, draw.Src)
	var panel image.Rectangle
	ui := &image.Paletted{Pix: c.drawDebrief(&panel), Stride: bounds.Dx(), Rect: bounds, Palette: c.debriefPalette()}
	draw.Draw(dst, panel, ui, panel.Min, draw.Src)
	strip := image.Rect(0, 191, 320, 200)
	draw.Draw(dst, strip, ui, strip.Min, draw.Src)
	return dst
}
