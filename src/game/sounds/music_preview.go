package sounds

import (
	"fmt"
	"gunship2000-assets/game/configuration"
)

// Preview uses the ordinary cue entry points, but leaves the end of a
// one-shot silent rather than starting a different composition in SETUP.
func (p *AudioPlayer) StartMusicPreview(owner string, event uint16, edition configuration.AudioEdition) error {
	if edition == configuration.EditionAmiga && !p.useAmigaMusic(event) {
		return fmt.Errorf("selected Amiga track unavailable")
	}
	p.Sync(owner, nil, false)
	if owner == "debrief" {
		p.PlayCue(event)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.intro == nil && edition != configuration.EditionAmiga {
		return fmt.Errorf("prepared PC track unavailable")
	}
	if owner == "debrief" {
		p.loop = nil
		if p.amiga != nil {
			p.amiga.background = false
		}
	}
	return nil
}
func (p *AudioPlayer) MusicPreviewActive(edition configuration.AudioEdition) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if edition == configuration.EditionAmiga {
		if p.amiga == nil || p.amiga.failed.Load() {
			return false, fmt.Errorf("could not read selected Amiga music")
		}
		return p.amiga.playing() && !p.amiga.finished, nil
	}
	if p.music != nil && p.music.failed.Load() {
		return false, fmt.Errorf("could not read prepared PC music")
	}
	return p.loop != nil || p.intro != nil && (p.musicFrames < uint64(p.intro.Frames()) || p.intro.LoopEndFrame > p.intro.LoopStartFrame && p.musicOwner == "debrief"), nil
}
