package sounds

import (
	"gunship2000-assets/game/assets"
	"math"
	"testing"
)

func TestRainPreviewLevels(t *testing.T) {
	for _, storm := range []float32{1, 1.45} {
		for _, level := range []int{0, 25, 50, 100} {
			p, err := NewAudioPlayer(&assets.AudioAssets{}, DefaultAudioPreferences())
			if err != nil {
				t.Fatal(err)
			}
			p.SetEffectsPaused(true)
			p.SetRainPreview(storm*float32(level)/50, true)
			out := make([]float32, 4096)
			var sum float64
			for range 8 {
				p.Render(out, len(out))
				for _, v := range out {
					if math.Abs(float64(v)) >= 1 {
						t.Fatal("clip")
					}
					sum += float64(v * v)
				}
			}
			if (level == 0) != (sum == 0) {
				t.Fatal(level, sum)
			}
			if math.Abs(p.rain.target-float64(storm)*float64(level)*195/50) > .01 {
				t.Fatal(p.rain.target)
			}
			p.SetRain(0)
			p.Render(out, len(out))
			for _, v := range out {
				if v != 0 {
					t.Fatal("pause")
				}
			}
			p.Stop()
		}
	}
}
