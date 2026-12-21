// Package atmosphere holds display-only tuning preferences.
package atmosphere

type Settings struct {
	Profiles     Profiles `json:"profiles"`
	Force        string   `json:"force_visibility"`
	GoodStart    int      `json:"good_fade_start"`
	LimitedStart int      `json:"limited_fade_start"`
	PoorStart    int      `json:"poor_fade_start"`
	Maximum      int      `json:"maximum_attenuation"`
	Divergence   int      `json:"attenuation_divergence"`
}

func Defaults() Settings {
	return Settings{Force: "Automatic", GoodStart: 85, LimitedStart: 40, PoorStart: 0, Maximum: 50, Divergence: 50}
}

func (s Settings) Normalized() Settings {
	// Controllers constructed without SETUP preferences use the defaults.
	// Loaded configurations always have a nonempty Force.
	if s == (Settings{}) {
		return Defaults()
	}
	switch s.Force {
	case "Automatic", "Excellent", "Good", "Limited", "Poor":
	default:
		s.Force = "Automatic"
	}
	s.Profiles = s.Profiles.normalized()
	defaults := Defaults()
	s.GoodStart = percentage(s.GoodStart, 5, defaults.GoodStart)
	s.LimitedStart = percentage(s.LimitedStart, 5, defaults.LimitedStart)
	s.PoorStart = percentage(s.PoorStart, 5, defaults.PoorStart)
	s.Maximum = percentage(s.Maximum, 1, defaults.Maximum)
	s.Divergence = percentage(s.Divergence, 1, defaults.Divergence)
	return s
}

func percentage(value, step, fallback int) int {
	if value < 0 || value > 100 || value%step != 0 {
		return fallback
	}
	return value
}
