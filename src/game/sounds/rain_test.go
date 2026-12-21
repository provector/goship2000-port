package sounds

import (
	"gunship2000-assets/game/assets"
	"testing"
)

func TestRainTransport(t *testing.T) {
	p, e := NewAudioPlayer(&assets.AudioAssets{}, DefaultAudioPreferences())
	if e != nil {
		t.Fatal(e)
	}
	out := make([]float32, 4096)
	silent := func() bool {
		for _, v := range out {
			if v != 0 {
				return false
			}
		}
		return true
	}
	p.SetRain(1)
	for range 4 {
		p.Render(out, len(out))
	}
	if silent() || p.rain.level <= 0 {
		t.Fatal("dry")
	}
	saved := p.rain
	p.SetEffectsPaused(true)
	p.Render(out, len(out))
	if !silent() || p.rain != saved {
		t.Fatal("pause")
	}
	p.SetEffectsPaused(false)
	p.SetSoundEffectsEnabled(false)
	p.Render(out, len(out))
	if !silent() {
		t.Fatal("mute")
	}
	p.SetSoundEffectsEnabled(true)
	p.SetRain(0)
	for range 16 {
		p.Render(out, len(out))
	}
	if !silent() || p.rain.active() {
		t.Fatal("decay")
	}
	p.SetRain(1.45)
	p.Render(out, len(out))
	p.Stop()
	if p.rain.active() {
		t.Fatal("cleanup")
	}
}
