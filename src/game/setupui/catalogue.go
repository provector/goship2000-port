package setupui

import (
	"fmt"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
	"strconv"
)

func integer(id string, p func(*configuration.Config) *int) Setting {
	return Setting{ID: id, Kind: "input", Get: func(c *configuration.Config) string { return strconv.Itoa(*p(c)) }, Set: func(c *configuration.Config, v string) error {
		n, e := strconv.Atoi(v)
		if e != nil {
			return fmt.Errorf("%s: integer required", id)
		}
		*p(c) = n
		return nil
	}}
}
func toggle(id string, p func(*configuration.Config) *bool) Setting {
	return Setting{ID: id, Kind: "toggle", Get: func(c *configuration.Config) string {
		if *p(c) {
			return "On"
		}
		return "Off"
	}, Set: func(c *configuration.Config, _ string) error { *p(c) = !*p(c); return nil }}
}
func text(id string, p func(*configuration.Config) *string) Setting {
	return Setting{ID: id, Kind: "input", Get: func(c *configuration.Config) string { return *p(c) }, Set: func(c *configuration.Config, v string) error { *p(c) = v; return nil }}
}

// The edit cursor belongs to this SETUP page only. Changing it never
// overrides the mission descriptor or writes an edit preference.
func profileSettings() []Setting {
	profile := 0
	get := func(c *configuration.Config) atmosphere.Profile { return c.Atmosphere.Independent()[profile] }
	put := func(c *configuration.Config, p atmosphere.Profile) {
		a := c.Atmosphere.Independent()
		a[profile] = p
		c.Atmosphere.Profiles = a
	}
	level := func(id string, i int) Setting {
		return Setting{ID: id, Kind: "level", Step: 1, Get: func(c *configuration.Config) string { return strconv.Itoa(get(c).Level(i)) }, Set: func(c *configuration.Config, v string) error {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 100 {
				return fmt.Errorf("select a level from 0 to 100")
			}
			p := get(c)
			p.SetLevel(i, n)
			put(c, p)
			return nil
		}}
	}
	return []Setting{
		{ID: "force_visibility", Kind: "choice", Choices: []string{"Automatic", "Excellent", "Good", "Limited", "Poor"}, Get: func(c *configuration.Config) string { return c.Atmosphere.Force }, Set: func(c *configuration.Config, v string) error { c.Atmosphere.Force = v; return nil }},
		{ID: "edit_profile", Kind: "cycle", Choices: atmosphere.Names[:], Get: func(*configuration.Config) string { return atmosphere.Names[profile] }, Set: func(_ *configuration.Config, v string) error {
			for i, name := range atmosphere.Names {
				if v == name {
					profile = i
					return nil
				}
			}
			return fmt.Errorf("unknown profile")
		}},
		level("profile_start", 0), level("profile_full", 1), level("profile_amount", 2),
		{ID: "profile_curve", Kind: "cycle", Choices: atmosphere.Curves[:], Get: func(c *configuration.Config) string { return get(c).Curve }, Set: func(c *configuration.Config, v string) error { p := get(c); p.Curve = v; put(c, p); return nil }},
		{ID: "reset_profile", Kind: "action", Set: func(c *configuration.Config, _ string) error { put(c, atmosphere.Trials()[profile]); return nil }},
		{ID: "reset_atmosphere", Kind: "action", Set: func(c *configuration.Config, _ string) error { c.Atmosphere = atmosphere.Defaults(); return nil }},
	}
}
func pointerSpeedSetting() Setting {
	s := integer("controller_pointer_speed", func(c *configuration.Config) *int { return &c.ControllerPointerSpeed })
	s.Kind = "level"
	return s
}
func windowSetting() Setting {
	return Setting{ID: "game_window", Kind: "choice", Choices: configuration.WindowChoices(),
		Get: func(c *configuration.Config) string { return c.WindowMode().Label(c.WindowWidth, c.WindowHeight) },
		Set: (*configuration.Config).SetWindowChoice}
}

func debugRendering(id string, disabled func(*configuration.Config) *bool) Setting {
	return Setting{ID: id, Kind: "cycle", Choices: []string{"Disabled", "Enabled"}, Get: func(c *configuration.Config) string {
		if *disabled(c) {
			return "Disabled"
		}
		return "Enabled"
	}, Set: func(c *configuration.Config, v string) error { *disabled(c) = v == "Disabled"; return nil }}
}

func drawingDistance(objects bool) Setting {
	id := "terrain_distance"
	if objects {
		id = "object_distance"
	}
	labels := append(distance.Labels(objects), "Entire Map")
	return Setting{ID: id, Kind: "distance", Choices: labels, Get: func(c *configuration.Config) string {
		d := c.GPU.DisplayDistance(c.Runtime)
		if objects {
			return labels[d.Objects]
		}
		return labels[d.Terrain]
	}, Set: func(c *configuration.Config, value string) error {
		for i, name := range labels {
			if name == value {
				if c.GPU.Renderer(c.Runtime) == configuration.Integer {
					return nil
				}
				d := &c.Runtime.Distance
				a := c.GPU.Levels(*d)
				old := a.Terrain
				if objects {
					old = a.Objects
				}
				c.GPU.Adjust(d, objects, i-old)
				return nil
			}
		}
		return fmt.Errorf("unknown distance %q", value)
	}}
}

func Catalogue(menu string) []Setting { return catalogueFor(menu, configuration.GraphicsDevice{}) }

func catalogueFor(menu string, gpu configuration.GraphicsDevice) []Setting {
	var a []Setting
	switch menu {
	case "graphics":
		a = []Setting{

			{ID: "render_scale", Kind: "choice", Choices: gpu.Sizes([]string{"1", "400x300", "2", "800x600", "1024x768", "1280x1024", "1600x1200"}), Get: func(c *configuration.Config) string {
				switch c.Runtime.SimulationResolution {
				case "320x200":
					return "1"
				case "640x480":
					return "2"
				}
				if c.Runtime.SimulationResolution != "" {
					return c.Runtime.SimulationResolution
				}
				return strconv.Itoa(c.Runtime.SimulationRenderScale)
			}, Set: func(c *configuration.Config, v string) error {
				switch v {
				case "1":
					v = "320x200"
				case "2":
					v = "640x480"
				}
				return c.Runtime.SetResolution(v)
			}},
			{ID: "renderer", Kind: "cycle", Choices: configuration.Renderers(), Get: func(c *configuration.Config) string {
				return c.GPU.Renderer(c.Runtime)
			}, Set: func(c *configuration.Config, name string) error { return c.GPU.Select(&c.Runtime, name) }},
			{ID: "adapter", Kind: "choice", Choices: configuration.AdapterChoices(), Get: func(c *configuration.Config) string {
				if c.GPU.Adapter == "" {
					return "Automatic"
				}
				return c.GPU.Adapter
			}, Set: func(c *configuration.Config, v string) error { c.GPU.Adapter = v; return nil }},
			{ID: "pattern_motion", Kind: "choice", Choices: configuration.PatternModes(),
				Get: func(c *configuration.Config) string { return configuration.PatternModes()[c.GPU.PatternIndex()] },
				Set: func(c *configuration.Config, v string) error { c.GPU.PatternMotion = v; return nil }},
			{ID: "presentation", Kind: "cycle", Choices: gpu.Rates(), Get: func(c *configuration.Config) string { return c.GPU.Rate(c.Runtime) }, Set: func(c *configuration.Config, v string) error {
				return c.GPU.SetRate(&c.Runtime, v)
			}},
		}
		window := windowSetting()
		window.Choices = gpu.Windows()
		if gpu.OpenGL {
			a = append(a, Setting{ID: "vsync", Kind: "toggle", Get: func(c *configuration.Config) string {
				if c.GPU.VSync {
					return "On"
				}
				return "Off"
			}, Set: func(c *configuration.Config, _ string) error { c.GPU.VSync = !c.GPU.VSync; return nil }})
		}
		a = append(a, window, Setting{ID: "draw_fps_cpu", Kind: "toggle", Get: func(c *configuration.Config) string {
			if c.DrawFPSCPU {
				return "True"
			}
			return "False"
		}, Set: func(c *configuration.Config, _ string) error { c.DrawFPSCPU = !c.DrawFPSCPU; return nil }}, drawingDistance(false), drawingDistance(true), Setting{ID: "legacy_defaults", Kind: "preset"}, Setting{ID: "modern_defaults", Kind: "preset"})
	case "sound":
		a = []Setting{
			{ID: "effects_enabled", Kind: "toggle", Get: func(c *configuration.Config) string {
				if c.SoundEffectsEnabled && c.SoundEffectsVolume > 0 {
					return "On"
				}
				return "Off"
			}, Set: func(c *configuration.Config, _ string) error { c.ToggleChannel(false); return nil }},
			{ID: "effects_volume", Kind: "level", Get: func(c *configuration.Config) string { return strconv.Itoa(c.SoundEffectsVolume) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.Atoi(v)
				if e != nil {
					return e
				}
				if n < 0 || n > 100 {
					return fmt.Errorf("effects_volume: must be0..100")
				}
				c.SetVolume(false, n)
				return nil
			}},
			{ID: "music_enabled", Kind: "toggle", Get: func(c *configuration.Config) string {
				if c.MusicEnabled && c.MusicVolume > 0 && c.Audio.MusicMode != configuration.MusicOff {
					return "On"
				}
				return "Off"
			}, Set: func(c *configuration.Config, _ string) error { c.ToggleChannel(true); return nil }},
			{ID: "music_volume", Kind: "level", Get: func(c *configuration.Config) string { return strconv.Itoa(c.MusicVolume) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.Atoi(v)
				if e != nil {
					return e
				}
				if n < 0 || n > 100 {
					return fmt.Errorf("music_volume: must be0..100")
				}
				c.SetVolume(true, n)
				return nil
			}},
			toggle("speech", func(c *configuration.Config) *bool { return &c.SpeechEnabled })}
		editions := soundEditionRows()
		a = append(a, editions[0], Setting{ID: "music_playlist", Kind: "playlist"})
		a = append(a, editions[1:]...)
		a = append(a, formationSetting())
	case "controls":
		a = []Setting{{ID: "joystick", Kind: "device"}, {ID: "basic_controls", Kind: "basic"}, {ID: "advanced_controls", Kind: "controller_advanced"}, {ID: "advanced_axis", Kind: "controller_axis"}, {ID: "collective_mode", Kind: "collective_mode"}, {ID: "collective_source_override", Kind: "collective_source"}, {ID: "reset_bindings", Kind: "reset_bindings"}}
	case "settings":
		a = []Setting{
			{ID: "port_preset", Kind: "choice", Choices: []string{"original", "modern"}, Get: (*configuration.Config).PortPreset, Set: (*configuration.Config).ApplyGamePreset},
			{ID: "visibility", Kind: "choice", Choices: []string{"original", "modern"}, Get: func(c *configuration.Config) string {
				if c.ModernVisibility {
					return "modern"
				}
				return "original"
			}, Set: func(c *configuration.Config, v string) error { c.ModernVisibility = v == "modern"; return nil }},
			text("original", func(c *configuration.Config) *string { return &c.Original }),
			text("amiga_installation", func(c *configuration.Config) *string { return &c.AmigaInstallation }),
			formationSetting(),
			pointerSpeedSetting(),
			{ID: "gps_divisor", Kind: "level", Get: func(c *configuration.Config) string { return strconv.Itoa(c.Runtime.GPSSpeed()) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.Atoi(v)
				if e != nil || n < 1 || n > 16 {
					return fmt.Errorf("choose speed 1 to 16")
				}
				c.Runtime.SetGPSSpeed(n)
				return nil
			}},
			{ID: "longbow_cockpit", Kind: "choice", Choices: []string{"original", "modern"}, Get: func(c *configuration.Config) string {
				if c.ModernLongbow {
					return "modern"
				}
				return "original"
			}, Set: func(c *configuration.Config, v string) error { c.ModernLongbow = v == "modern"; return nil }},
			{ID: "career_end_presentation", Kind: "choice", Choices: []string{configuration.CareerEndOriginal, configuration.CareerEndPort}, Get: func(c *configuration.Config) string {
				if c.CareerEndPresentation == configuration.CareerEndOriginal {
					return configuration.CareerEndOriginal
				}
				return configuration.CareerEndPort
			}, Set: func(c *configuration.Config, v string) error {
				c.CareerEndPresentation = v
				return nil
			}},
			{ID: "saves_location", Kind: "location"}, integer("recording", func(c *configuration.Config) *int { return &c.ReplayMaxMiB }), {ID: "mouse_capture", Kind: "choice", Choices: []string{"click", "disabled"}, Get: func(c *configuration.Config) string { return c.Runtime.MouseCapture }, Set: func(c *configuration.Config, v string) error { c.Runtime.MouseCapture = v; return nil }},
			{ID: "avoidance_policy", Kind: "choice", Choices: []string{"legacy", "corrected"}, Get: func(c *configuration.Config) string { return string(c.Runtime.AvoidancePolicy) }, Set: func(c *configuration.Config, v string) error {
				c.Runtime.AvoidancePolicy = configuration.AvoidancePolicy(v)
				return nil
			}}, toggle("field_pattern", func(c *configuration.Config) *bool { return &c.SimplifiedFields }), toggle("legacy_copy_protection", func(c *configuration.Config) *bool { return &c.LegacyCopyProtection })}
	case "debug":
		a = []Setting{
			toggle("enemy_ai", func(c *configuration.Config) *bool { return &c.Runtime.DisableEnemyAI }),
			toggle("wingmen_ai", func(c *configuration.Config) *bool { return &c.Runtime.DisableWingmenAI }),
			debugRendering("improved_visibility", func(c *configuration.Config) *bool { return &c.Runtime.Distance.DisableImproved }),
			debugRendering("object_lod", func(c *configuration.Config) *bool { return &c.Runtime.Distance.DisableObjectLOD }),
			debugRendering("vegetation_lod", func(c *configuration.Config) *bool { return &c.Runtime.Distance.DisableVegetationLOD }),
			{ID: "atmospheric_visibility", Kind: "atmospheric_visibility"},
			{ID: "logging", Kind: "logging"},
			{ID: "advanced", Kind: "advanced"},
		}
	case "atmospheric_visibility":
		a = append(profileSettings(), weatherSettings()...)
	case "logging":
		a = []Setting{
			toggle("show_log", func(c *configuration.Config) *bool { return &c.Logging.ShowLog }),
			{ID: "log_level", Kind: "choice", Choices: []string{"DEBUG", "INFO", "WARN", "ERROR"}, Get: func(c *configuration.Config) string { return c.Logging.Level }, Set: func(c *configuration.Config, v string) error { c.Logging.Level = v; return nil }},
			toggle("write_log", func(c *configuration.Config) *bool { return &c.Logging.WriteLog }),
			integer("log_limit", func(c *configuration.Config) *int { return &c.Logging.FileLimitMB }),
			text("log_name", func(c *configuration.Config) *string { return &c.Logging.FileName }),
			{ID: "terminal_target", Kind: "cycle", Choices: []string{"system", "custom"}, Get: func(c *configuration.Config) string { return c.Logging.TerminalTarget }, Set: func(c *configuration.Config, v string) error { c.Logging.TerminalTarget = v; return nil }},
		}
	case "advanced":
		a = []Setting{
			integer("fade", func(c *configuration.Config) *int { return &c.FadeMilliseconds }),
			text("assets", func(c *configuration.Config) *string { return &c.Assets }), text("saves", func(c *configuration.Config) *string { return &c.Saves }),
			toggle("square_pixels", func(c *configuration.Config) *bool { return &c.SquarePixels }),
			{ID: "music_mode", Kind: "choice", Choices: []string{"all", "background_off", "off"}, Get: func(c *configuration.Config) string { return string(c.Audio.MusicMode) }, Set: func(c *configuration.Config, v string) error {
				c.Audio.MusicMode = configuration.MusicMode(v)
				return nil
			}},
			integer("repeat_delay", func(c *configuration.Config) *int { return &c.Runtime.CollectiveRepeatDelayMS }), integer("repeat_interval", func(c *configuration.Config) *int { return &c.Runtime.CollectiveRepeatIntervalMS }), integer("queue", func(c *configuration.Config) *int { return &c.Runtime.CommandQueueCapacity }),
			{ID: "dev_seed", Kind: "input", Get: func(c *configuration.Config) string { return strconv.FormatUint(c.Development.Seed, 10) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.ParseUint(v, 10, 64)
				c.Development.Seed = n
				return e
			}},
			{ID: "tick_rate", Kind: "input", Get: func(c *configuration.Config) string { return fmt.Sprint(c.Development.TickRate) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.ParseFloat(v, 64)
				c.Development.TickRate = n
				return e
			}},
			{ID: "preview_rate", Kind: "input", Get: func(c *configuration.Config) string { return fmt.Sprint(c.Development.PreviewRate) }, Set: func(c *configuration.Config, v string) error {
				n, e := strconv.ParseFloat(v, 64)
				c.Development.PreviewRate = n
				return e
			}},
			integer("arrangement", func(c *configuration.Config) *int { return &c.Development.Arrangement }), integer("cockpit_aircraft", func(c *configuration.Config) *int { return &c.Development.CockpitAircraft }), toggle("pointer", func(c *configuration.Config) *bool { return &c.Development.Pointer }), integer("pointer_x", func(c *configuration.Config) *int { return &c.Development.PointerX }), integer("pointer_y", func(c *configuration.Config) *int { return &c.Development.PointerY }), toggle("visual_paused", func(c *configuration.Config) *bool { return &c.Development.VisualPaused }), {ID: "cli_commands", Kind: "commands"}}
	}
	return append([]Setting{{ID: "back", Kind: "back"}}, a...)
}

func formationSetting() Setting {
	return Setting{ID: "amiga_squad_formation_ambience", Kind: "toggle", Get: func(c *configuration.Config) string {
		if c.AmigaSquadFormationAmbience {
			return "True"
		}
		return "False"
	}, Set: func(c *configuration.Config, _ string) error {
		c.AmigaSquadFormationAmbience = !c.AmigaSquadFormationAmbience
		return nil
	}}
}

// This cursor only selects a profile to edit. It never forces flight weather.
func weatherSettings() []Setting {
	effect := "Rain"
	level := func(id string, channel int) Setting {
		return Setting{ID: id, Kind: "level", Step: 1, Get: func(c *configuration.Config) string {
			gain := c.GPU.Weather.Normalized().Gains(effect)[channel]
			return strconv.Itoa(int(atmosphere.WeatherPercent(channel, gain) + .5))
		}, Set: func(c *configuration.Config, value string) error {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > 100 {
				return fmt.Errorf("select a level from 0 to 100")
			}
			w := c.GPU.Weather.Normalized()
			gains := w.Gains(effect)
			gains[channel] = atmosphere.WeatherGain(channel, n)
			w.SetGains(effect, gains)
			c.GPU.Weather = w
			return nil
		}}
	}
	return []Setting{
		{ID: "weather_mode", Kind: "cycle", Choices: atmosphere.Modes, Get: func(c *configuration.Config) string { return c.GPU.Weather.Normalized().Mode }, Set: func(c *configuration.Config, v string) error {
			w := c.GPU.Weather.Normalized()
			w.Mode = v
			c.GPU.Weather = w
			return nil
		}},
		{ID: "weather_effect", Kind: "cycle", Choices: atmosphere.Effects[2:], Get: func(*configuration.Config) string { return effect }, Set: func(_ *configuration.Config, v string) error { effect = v; return nil }},
		level("weather_intensity", 0), level("weather_density", 1), level("weather_wind", 2), level("weather_speed", 3),
		{ID: "weather_reset", Kind: "action", Set: func(c *configuration.Config, _ string) error {
			c.GPU.Weather = c.GPU.Weather.Normalized()
			c.GPU.Weather.SetGains(effect, atmosphere.Original().Gains(effect))
			return nil
		}},
	}
}
