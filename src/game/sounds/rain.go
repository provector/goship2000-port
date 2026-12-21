package sounds

// One continuous filtered noise bed. Its private generator has no shared
// seed, loop seam, playback handle or effect channel. Levels use PCM units.
type rainBed struct {
	seed                     uint32
	low, body, level, target float64
}

func (r *rainBed) active() bool { return r.target != 0 || r.level != 0 }

// SetRain is driven by the submitted world, including device fallback.
func (p *AudioPlayer) SetRain(gain float32) {
	p.SetRainPreview(gain, false)
}

// SetRainPreview lets the weather editor audition only the bed while
// ordinary effects, including speech and rotor playback, remain held.
func (p *AudioPlayer) SetRainPreview(gain float32, preview bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.rainPreview = preview
		p.rain.target = float64(min(max(gain, 0), 4)) * 195
	}
}
func (r *rainBed) sample() float64 {
	// 120 ms slew, also on renderer switches. Decay to a true idle state.
	r.level += (r.target - r.level) / (.12 * audioFMRate)
	if r.target == 0 && r.level < .1 {
		*r = rainBed{}
		return 0
	}
	r.seed = r.seed*1664525 + 1013904223
	white := float64(int32(r.seed)) / 2147483648
	r.body += .46 * (white - r.body)
	r.low += .045 * (r.body - r.low)
	return (r.body - r.low) * r.level
}
