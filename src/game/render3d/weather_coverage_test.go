package render3d

import (
	"bytes"
	"testing"
)

func TestWeatherCoverage(t *testing.T) {
	s := Scene{View: FullView()}
	buf := make([]byte, 64000)
	if s.WeatherCoverage(buf) {
		t.Fatal("clear")
	}
	s.Environment = &EnvironmentState{noise: []uint16{0, 99, 99, 63679, 63680, 65535}}
	remap := make([]byte, 256)
	for i := range remap {
		remap[i] = byte(i + 1)
	}
	check := func() {
		dst := make([]byte, 64000)
		if e := s.Environment.applyPixels(dst, remap, 199); e != nil {
			t.Fatal(e)
		}
		before := *s.Environment
		for range 3 {
			if !s.WeatherCoverage(buf) || !bytes.Equal(dst, buf) || s.Environment.RNG != before.RNG || s.Environment.PixelSeed != before.PixelSeed {
				t.Fatal("logical weather diverged")
			}
		}
	}
	check()
	s.Environment = &EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 0x3ffc}
	s.Environment.Step(16)
	check()
	if len(s.Environment.noise) < 7000 {
		t.Fatal("inactive witness")
	}
}
