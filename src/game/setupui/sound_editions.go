package setupui

import "gunship2000-assets/game/configuration"

func soundEditionRows() []Setting {
	choices := []string{string(configuration.EditionPC), string(configuration.EditionAmiga)}
	row := func(id string, field func(*configuration.AudioConfig) *configuration.AudioEdition) Setting {
		return Setting{ID: id, Kind: "choice", Choices: choices, Get: func(c *configuration.Config) string { return string(field(&c.Audio).EffectivePreference()) }, Set: func(c *configuration.Config, v string) error {
			*field(&c.Audio) = configuration.AudioEdition(v).EffectivePreference()
			return nil
		}}
	}
	return []Setting{
		{ID: "sound_preset", Kind: "choice", Choices: choices, Get: func(c *configuration.Config) string { return c.Audio.Preset() }, Set: func(c *configuration.Config, v string) error {
			c.Audio.AudioEditions = configuration.UniformEditions(configuration.AudioEdition(v).EffectivePreference())
			return nil
		}},
		{ID: "music_edition", Kind: "choice", Choices: choices, Get: func(c *configuration.Config) string { return string(c.Audio.MusicSelection()) }, Set: func(c *configuration.Config, v string) error {
			c.Audio.SetAllMusic(configuration.AudioEdition(v))
			return nil
		}},
		{ID: "menu_effects_edition", Kind: "choice", Choices: choices, Get: func(c *configuration.Config) string { return string(c.Audio.MenuSource()) }, Set: func(c *configuration.Config, v string) error {
			c.Audio.MenuEffects = configuration.AudioEdition(v).EffectivePreference()
			return nil
		}},
		{ID: "sim_effects_edition", Kind: "choice", Choices: choices, Get: func(c *configuration.Config) string { return string(c.Audio.Effects.EffectivePreference()) }, Set: func(c *configuration.Config, v string) error {
			c.Audio.MenuEffects = c.Audio.MenuSource()
			c.Audio.Effects = configuration.AudioEdition(v).EffectivePreference()
			return nil
		}},
		row("speech_edition", func(a *configuration.AudioConfig) *configuration.AudioEdition { return &a.Speech }),
		row("rotor_edition", func(a *configuration.AudioConfig) *configuration.AudioEdition { return &a.Rotor }),
	}
}
