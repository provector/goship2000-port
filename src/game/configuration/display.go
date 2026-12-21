package configuration

import (
	"fmt"
	"slices"
)

// WindowMode concerns the OS game window only. It is outside recorded runtime options.
type WindowMode uint8

const (
	Windowed WindowMode = iota
	Borderless
	FullScreen
)
const BorderlessLabel = "Borderless F"
const FullScreenLabel = "Fullscreen"

func WindowChoices() []string {
	return append(WindowResolutions(), BorderlessLabel, FullScreenLabel)
}
func (c Config) WindowMode() WindowMode {
	if !c.Fullscreen {
		return Windowed
	}
	if c.BorderlessFullscreen {
		return Borderless
	}
	return FullScreen
}
func (m WindowMode) Label(w, h int) string {
	switch m {
	case Borderless:
		return BorderlessLabel
	case FullScreen:
		return FullScreenLabel
	}
	return fmt.Sprintf("%dx%d", w, h)
}
func (c *Config) SetWindowMode(mode WindowMode) {
	c.Fullscreen = mode != Windowed
	c.BorderlessFullscreen = mode == Borderless
}
func (c *Config) SetWindowChoice(value string) error {
	switch value {
	case BorderlessLabel:
		c.SetWindowMode(Borderless)
	case FullScreenLabel:
		c.SetWindowMode(FullScreen)
	default:
		if !slices.Contains(c.GPU.Sizes(WindowResolutions()), value) {
			return fmt.Errorf("unsupported window size %q", value)
		}
		fmt.Sscanf(value, "%dx%d", &c.WindowWidth, &c.WindowHeight)
		c.SetWindowMode(Windowed)
	}
	return nil
}

// WindowPreset checks the whole pair. A renderer switch may temporarily
// hide an extended choice without invalidating the saved window size.
func WindowPreset(width, height int) bool {
	return slices.Contains((GraphicsDevice{OpenGL: true}).Sizes(WindowResolutions()), Windowed.Label(width, height))
}

func DisplayResolutions() []string {
	return []string{"320x200", "400x300", "640x480", "800x600", "1024x768", "1280x1024", "1600x1200"}
}
func WindowResolutions() []string {
	return []string{"640x480", "800x600", "1024x768", "1280x1024", "1600x1200"}
}

func (o *RuntimeOptions) SetResolution(value string) error {
	switch value {
	case "320x200":
		o.SimulationRenderScale = 1
	case "640x480":
		o.SimulationRenderScale = 2
	case "400x300", "800x600", "1024x768", "1280x1024", "1600x1200", "1920x1440", "2880x2160":
	default:
		return fmt.Errorf("unsupported internal resolution %q", value)
	}
	o.SimulationResolution = value
	return nil
}
func (o *RuntimeOptions) SetFramerate(mode string) { o.PresentationMode = mode; o.PresentationFPS = 60 }

func ExtendedSize(v string) bool { return v == "1920x1440" || v == "2880x2160" }

func (g GraphicsDevice) Sizes(base []string) []string {
	if g.OpenGL {
		return append(base, "1920x1440", "2880x2160")
	}
	return base
}
func (g GraphicsDevice) Windows() []string {
	return append(g.Sizes(WindowResolutions()), BorderlessLabel, FullScreenLabel)
}
func (g GraphicsDevice) Rates() []string {
	if g.OpenGL {
		return []string{"stepped", "30fps", "smooth", "120fps", "144fps", "240fps"}
	}
	return []string{"stepped", "smooth"}
}
func (g GraphicsDevice) Rate(r RuntimeOptions) string {
	if g.OpenGL && r.PresentationMode == "smooth" && r.PresentationFPS != 60 {
		v := fmt.Sprintf("%dfps", r.PresentationFPS)
		if slices.Contains(g.Rates(), v) {
			return v
		}
	}
	return r.PresentationMode
}
func (g GraphicsDevice) SetRate(r *RuntimeOptions, v string) error {
	if !slices.Contains(g.Rates(), v) {
		return fmt.Errorf("unsupported framerate %q", v)
	}
	if v == "stepped" || v == "smooth" {
		r.SetFramerate(v)
	} else {
		r.SetFramerate("smooth")
		fmt.Sscanf(v, "%dfps", &r.PresentationFPS)
	}
	return nil
}
