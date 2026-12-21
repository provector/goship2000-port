//go:build !headless

package menus

import (
	"bytes"
	"gunship2000-assets/game/render3d"
	"testing"
)

func TestGL6aSnowDisplayPulse(t *testing.T) {
	bank := make([]byte, 768)
	for i := 429; i < 432; i++ {
		bank[i] = 63
	}
	p, err := render3d.NewPaletteState(bank, bank)
	if err != nil {
		t.Fatal(err)
	}
	base := bytes.Clone(p.RGB6())
	env := &render3d.EnvironmentState{Prefix: "ANTC", PulseVisible: true, PulseAmplitude: 12}
	p.PublishWeather(env)
	flash := bytes.Clone(p.RGB6())
	if flash[16*3] != 12 {
		t.Fatal("missing pulse in historical control")
	}
	for _, effect := range []string{"", "Blizzard", "Snow", "Blizzard"} {
		want := flash
		if effect == "Snow" {
			want = base
		}
		got := (artisticLayer{effect: effect}).displayPalette(p, env)
		if !bytes.Equal(got.RGB6(), want) || !bytes.Equal(p.RGB6(), flash) {
			t.Fatal("wrong visible bank or shared palette mutation", effect)
		}
	}
}
