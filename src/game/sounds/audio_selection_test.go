package sounds

import (
	"fmt"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"os"
	"path/filepath"
	"testing"
)

func TestMenuAndSimEditionMatrix(t *testing.T) {
	for _, menu := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
		for _, sim := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
			t.Run(string(menu)+"-"+string(sim), func(t *testing.T) {
				p := effectsFixture(t)
				defer p.Stop()
				p.prefs.Editions.MenuEffects = menu
				p.prefs.Editions.Effects = sim
				p.assets.Clips = map[string]*assets.AudioClip{"gs4_24": {Samples: []int16{12345}}}
				p.PlayCue(0x24)
				p.PlayIntroAction(IntroLaunch, 0)
				if (p.fx.mask != 0) != (menu == configuration.EditionAmiga) || (p.fx.pending != 0) != (menu == configuration.EditionAmiga) || (p.effect != nil) != (menu == configuration.EditionPC) {
					t.Fatal("menu/intro", p.Status())
				}
				if p.FailedLandingAudio(true, false, FlightListener{}) != (sim == configuration.EditionAmiga) || (p.fx.landing.next != 0) != (sim == configuration.EditionAmiga) {
					t.Fatal("terminal effect route")
				}
				p.fx = nil
				if p.AmigaLandingEffects() || p.playFrontEffectLocked(0) {
					t.Fatal("missing pack did not fall back")
				}
			})
		}
	}
}
func TestMixedPlaylistThroughPlayer(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_PREPARED")
	bank := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if dir == "" || bank == "" {
		t.Skip("requires prepared PC and Amiga music")
	}
	a, err := assets.LoadAudioAssets(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.AmigaMusicPath = filepath.Join(filepath.Dir(bank), "amiga-music.g2pak")
	for _, office := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
		other := configuration.EditionAmiga
		if office == other {
			other = configuration.EditionPC
		}
		prefs := DefaultAudioPreferences()
		prefs.Editions.SetAllMusic(other)
		prefs.Editions.SetMusicSource(configuration.OfficeMusic, office)
		p, err := NewAudioPlayer(a, prefs)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Stop()
		p.Sync("office", nil, false)
		if (p.Status().AmigaSong == "00") != (office == configuration.EditionAmiga) {
			t.Fatal("office", p.Status())
		}
		for _, song := range configuration.MusicEvents {
			if song.Event == configuration.OfficeMusic {
				continue
			}
			p.Sync("debrief", []uint16{song.Event}, false)
			if other == configuration.EditionAmiga && p.Status().AmigaSong != fmt.Sprintf("%02d", song.Song) || other == configuration.EditionPC && p.Status().AmigaSong != "" {
				t.Fatal(song, p.Status())
			}
			if p.intro != a.Clips[fmt.Sprintf("gs4_%02x", song.Event)] {
				t.Fatal("wrong PC clip", song)
			}
		}
		p.Sync("debrief", []uint16{0x1b}, false)
		if other == configuration.EditionAmiga {
			p.amiga.finished = true
		} else {
			p.musicFrames = p.intro.BusyEndFrame
		}
		p.RenderStereo(make([]float32, 2), 1)
		if (p.Status().AmigaSong == "00") != (office == configuration.EditionAmiga) {
			t.Fatal("wrong Office follow-on", p.Status())
		}
	}
}

func TestPreviewRenditionsAndGain(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_PREPARED")
	bank := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if dir == "" || bank == "" {
		t.Skip("requires private prepared assets")
	}
	a, err := assets.LoadAudioAssets(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.AmigaMusicPath = filepath.Join(filepath.Dir(bank), "amiga-music.g2pak")
	for _, source := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
		prefs := DefaultAudioPreferences()
		prefs.MusicVolume = .5
		prefs.Editions.SetAllMusic(source)
		preview, err := NewAudioPlayer(a, prefs)
		if err != nil {
			t.Fatal(err)
		}
		defer preview.Stop()
		prefs.MusicVolume = 1
		live, err := NewAudioPlayer(a, prefs)
		if err != nil {
			t.Fatal(err)
		}
		defer live.Stop()
		for _, e := range configuration.MusicEvents {
			t.Run(fmt.Sprintf("%s-%02x", source, e.Event), func(t *testing.T) {
				owner := "debrief"
				cues := []uint16{e.Event}
				if e.Event == configuration.OfficeMusic {
					owner = "office"
					cues = nil
				}
				if err := preview.StartMusicPreview(owner, e.Event, source); err != nil {
					t.Fatal(err)
				}
				live.Sync(owner, cues, false)
				if ok, err := preview.MusicPreviewActive(source); !ok || err != nil {
					t.Fatal("preview not active", err)
				}
				frames := 8192
				if source == configuration.EditionPC {
					// Some original AdLib cues have a substantial authored rest before the first note.
					frames = assets.AudioSampleRate
				}
				x, y := make([]float32, 2*frames), make([]float32, 2*frames)
				preview.RenderStereo(x, len(x)/2)
				live.RenderStereo(y, len(y)/2)
				audible := false
				for i, v := range y {
					if x[i] != v*.5 {
						t.Fatalf("frame %d differs at half gain", i/2)
					}
					audible = audible || v != 0
				}
				if !audible {
					t.Fatal("unexpected silent attack")
				}
			})
		}
	}
}
