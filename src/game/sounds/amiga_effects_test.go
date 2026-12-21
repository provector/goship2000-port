package sounds

import (
	"slices"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

func effectsFixture(t *testing.T) *AudioPlayer {
	t.Helper()
	prefs := DefaultAudioPreferences()
	p, err := NewAudioPlayer(&assets.AudioAssets{}, prefs)
	if err != nil {
		t.Fatal(err)
	}
	p.prefs.Editions.Effects = configuration.EditionAmiga
	p.fx = &amigaEffects{}
	for _, row := range []int{0, 1, 17, 19, 21, 22, 30, 31, 32} {
		w := effectWave{[]byte{127, 99, 254, 254, 1, 10, 220, 128}, 131}
		if row <= 1 {
			w.frames = 0
		}
		p.fx.flight[row] = w
	}
	for _, i := range []int{0, 1, 2, 3, 4, 5, 6, 7, 25, 45} {
		p.fx.front[i] = make([]int16, 27)
		for n := range p.fx.front[i] {
			p.fx.front[i][n] = int16(2000 + 300*i + n)
		}
	}
	return p
}
func TestAmigaEffectPoolAdmissionAndMute(t *testing.T) {
	p := effectsFixture(t)
	for i := 1; i <= 8; i++ {
		if !p.flightEffectLocked(21, i, 292, i, i, 5, false) {
			t.Fatal(i)
		}
	}
	if p.flightEffectLocked(21, 9, 292, 64, 64, 1, false) {
		t.Fatal("low priority displaced an audible source")
	}
	if !p.flightEffectLocked(19, 10, 1024, 23, 12, 10, false) {
		t.Fatal("important request discarded")
	}
	s := p.Status().AmigaEffects
	if s.Active != 8 || s.Peak != 8 || s.Dropped != 1 || s.Replaced != 1 || p.fx.voices[0].owner != 10 {
		t.Fatal(s)
	}
	p.SetSoundEffectsEnabled(false)
	if p.fx.status.Active != 0 || p.fx.mask != 0 {
		t.Fatal("mute retained effects")
	}
	pcm := make([]float32, 256)
	p.SetSoundEffectsEnabled(true)
	p.RenderStereo(pcm, len(pcm)/2)
	for _, x := range pcm {
		if x != 0 {
			t.Fatal("stale sound")
		}
	}
}
func TestAmigaEffectsContinuousPhaseAndFragmentation(t *testing.T) {
	render := func(block int) []float32 {
		p := effectsFixture(t)
		out := make([]float32, 600*2)
		consume := func(start, end int) {
			for n := start; n < end; {
				k := min(block, end-n)
				p.RenderStereo(out[2*n:2*(n+k)], k)
				n += k
			}
		}
		p.flightEffectLocked(1, 12, 1536, 23, 3, 5, true)
		consume(0, 185)
		old := p.fx.voices[0]
		p.flightEffectLocked(1, 12, 1280, 2, 19, 5, true)
		v := p.fx.voices[0]
		if old.phase != v.phase || old.index != v.index || p.fx.status.Started != 1 {
			t.Fatal("position reset on update")
		}
		p.SetEffectsPaused(true)
		consume(185, 227)
		p.SetEffectsPaused(false)
		consume(227, 492)
		p.stopEffectOwnerLocked(12)
		consume(492, 600)
		if p.fx.status.Active != 0 {
			t.Fatal("owner leaked")
		}
		return out
	}
	a, b := render(1), render(127)
	if !slices.Equal(a, b) {
		t.Fatal("buffer-size dependence")
	}
	if a[100] == a[101] || a[2*250] == a[2*250+1] {
		t.Fatal("stereo gain collapsed")
	}
	for _, x := range append(a[370:454:454], a[2*(492+effectRampFrames):]...) {
		if x != 0 {
			t.Fatal("pause or release tail leaked")
		}
	}
}
func TestAmigaEffectIntroCrossingsAndCancelling(t *testing.T) {
	p := effectsFixture(t)
	p.PlayIntroEffect(25, 2)
	p.PlayIntroEffect(25, 7)
	p.PlayIntroEffect(45, 12)
	out := make([]float32, 2*50)
	p.RenderStereo(out, 50)
	scale := func(program, gain int) float32 { return float32((2000+300*program)*gain/1000) / 32768 }
	for _, a := range []struct{ n, id int }{{2, 25}, {7, 25}, {12, 45}} {
		if out[a.n*2] != scale(a.id, 930) || out[a.n*2+1] != scale(a.id, 215) {
			t.Fatal("intro", a, out[a.n*2:a.n*2+2])
		}
	}
	if out[2] != 0 || out[2*39] != 0 || p.fx.status.Started != 3 || p.fx.status.Peak != 1 {
		t.Fatal("wrong intro count, start or end")
	}
	p.PlayIntroEffect(25, 8)
	p.StopIntroEffects()
	p.RenderStereo(out, 50)
	for _, x := range out {
		if x != 0 {
			t.Fatal("late skipped intro")
		}
	}
	p.prefs.Editions.Effects = configuration.EditionPC
	p.PlayIntroEffect(45, 0)
	p.RenderStereo(out, 50)
	if p.fx.status.Started != 3 {
		t.Fatal("PC intro changed")
	}
}
func TestAmigaEffectLaunchKeepsItsOwnHead(t *testing.T) {
	p := effectsFixture(t)
	p.flightEffectLocked(22, 4, 1024, 20, 20, 15, false)
	if p.flightEffectLocked(1, 4, 1536, 20, 20, 8, true) {
		t.Fatal("moving sound cut off launch")
	}
	p.flightEffectLocked(19, 6, 1024, 2, 8, 2, false)
	p.flightEffectLocked(19, 7, 1024, 2, 8, 2, false)
	if p.fx.status.Active != 3 {
		t.Fatal("merged distinct object and projectile ends")
	}
	p.RenderStereo(make([]float32, 2*132), 132)
	if p.fx.status.Active != 0 || !p.flightEffectLocked(1, 4, 1536, 20, 20, 8, true) {
		t.Fatal("launch did not relinquish owner")
	}
	p.ResetFlightEffectVoices()
	if p.fx.status.Active != 0 {
		t.Fatal("mission exit retained owner")
	}
}
func TestAmigaEffectsCallbackAllocation(t *testing.T) {
	p := effectsFixture(t)
	block := make([]float32, 1024)
	for i := 1; i <= 8; i++ {
		p.flightEffectLocked(1, i, 1280, 3, 9, 8, true)
	}
	a := testing.AllocsPerRun(100, func() { p.RenderStereo(block, 512) })
	if a != 0 {
		t.Fatalf("callback allocations %.3f", a)
	}
}

func TestAmigaBurstLifetime(t *testing.T) {
	p, ref := effectsFixture(t), effectsFixture(t)
	l := FlightListener{}
	burst := FlightOccurrence{Action: ShortRelease, Owner: 101}
	if !ref.DispatchFlightEffect(7, burst, l) {
		t.Fatal("reference")
	}
	want := make([]float32, 262)
	ref.RenderStereo(want, 131)
	got := make([]float32, len(want))
	for i := 0; i < 131; i++ {
		p.DispatchFlightEffect(7, burst, l)
		if i == 40 {
			p.SetEffectsPaused(true)
			silence := make([]float32, 300)
			p.RenderStereo(silence, 150)
			if !slices.Equal(silence, make([]float32, 300)) {
				t.Fatal("pause")
			}
			p.SetEffectsPaused(false)
		}
		p.RenderStereo(got[2*i:2*i+2], 1)
	}
	if s := p.Status().AmigaEffects; s.Started != 1 || s.Peak != 1 || s.Active != 0 || !slices.Equal(got, want) {
		t.Fatalf("retrigger changed PCM, phase or timer: %+v", s)
	}
	p.DispatchFlightEffect(7, burst, l)
	other := burst
	other.Owner++
	p.DispatchFlightEffect(0x29, other, l)
	p.DispatchFlightEffect(4, FlightOccurrence{}, l)
	bay := FlightOccurrence{Action: BayToggled, Owner: 100}
	p.DispatchFlightEffect(0, bay, l)
	p.RenderStereo(got[:20], 10)
	p.DispatchFlightEffect(0, bay, l)
	if s := p.Status().AmigaEffects; s.Active != 4 || s.Started != 6 || p.fx.voices[3].remaining != 131 {
		t.Fatal("distinct owners and bay replacement", s)
	}
	p.ResetFlightEffectVoices()
	if p.Status().AmigaEffects.Active != 0 {
		t.Fatal("flight reset")
	}
	p.DispatchFlightEffect(7, burst, l)
	p.RenderStereo(got, 131)
	if !slices.Equal(got, want) {
		t.Fatal("stale phase after reset")
	}
}
