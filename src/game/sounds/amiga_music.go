package sounds

import (
	"encoding/binary"
	"math"
	"sync/atomic"

	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/diagnostics"
)

// Unavailable packs preserve the stored preference and use the PC voices.
func availableEditions(preference configuration.AudioEditions, musicReady, effectsReady, speechReady, rotorReady bool) configuration.AudioEditions {
	effective := configuration.UniformEditions(configuration.EditionPC)
	if musicReady {
		effective.Music = preference.Music.EffectivePreference()
		effective.Playlist = preference.Playlist
	}
	if effectsReady {
		effective.Effects = preference.Effects.EffectivePreference()
		effective.MenuEffects = preference.MenuEffects
	}
	if speechReady {
		effective.Speech = preference.Speech.EffectivePreference()
	}
	if rotorReady {
		effective.Rotor = preference.Rotor.EffectivePreference()
	}
	return effective
}

type audioOutcome uint8

const (
	unresolvedMapping audioOutcome = iota
	mappedResource
	pcFallback
	intentionalSilence
)

type musicRoute struct {
	outcome audioOutcome
	song    int
}

// This table is scoped to the front-end GS4 module. It never interprets a GS2 flight event.
func gs4MusicRoute(event uint16) musicRoute {
	route, ok := configuration.FindMusicEvent(event)
	if !ok {
		return musicRoute{outcome: unresolvedMapping}
	}
	return musicRoute{mappedResource, route.Song}
}
func ownerMusicRoute(owner string) musicRoute {
	switch owner {
	case "office":
		return gs4MusicRoute(0x1d)
	case "title", "logo":
		return musicRoute{outcome: pcFallback}
	default:
		return musicRoute{outcome: intentionalSilence}
	}
}

type pageKey struct{ song, number int }
type stereoPage struct {
	pageKey
	pcm []byte
}

var amigaSongNames = [...]string{"00", "01", "02", "03", "04", "05", "06", "07", "08"}

type amigaMusic struct {
	starved                               uint64
	pack                                  *amigamusic.PlaybackPack
	warm                                  map[pageKey]*stereoPage // Immutable attack and loop-head pages.
	slots                                 [4]atomic.Pointer[stereoPage]
	requests                              chan pageKey
	quit, done                            chan struct{}
	failed                                atomic.Bool
	bounds                                [9]amigamusic.Bounds
	song, frame, remainder                int
	repeat, background, wrapped, finished bool
	current                               *stereoPage
	pending                               [4]atomic.Int64
}

func openAmigaMusic(path string) (*amigaMusic, error) {
	pack, err := amigamusic.OpenPlayback(path)
	if err != nil {
		return nil, err
	}
	m := &amigaMusic{pack: pack, warm: make(map[pageKey]*stereoPage), requests: make(chan pageKey, 8), quit: make(chan struct{}), done: make(chan struct{}), song: -1}
	for song := range m.bounds {
		b, _ := pack.Bounds(song)
		m.bounds[song] = b
		if song == 1 {
			continue
		} // Playable in the pack, with no confirmed game caller.
		pages := []int{0, b.LoopStartFrame / amigamusic.PageFrames}
		if song == 0 {
			pages = append(pages, (b.LoopEndFrame-1)/amigamusic.PageFrames)
		}
		for _, number := range pages {
			k := pageKey{song, number}
			if m.warm[k] != nil {
				continue
			}
			raw, err := pack.ReadPage(song, number)
			if err != nil {
				pack.Close()
				return nil, err
			}
			m.warm[k] = &stereoPage{k, raw}
		}
	}
	go m.run()
	return m, nil
}
func (m *amigaMusic) run() {
	defer close(m.done)
	defer m.pack.Close()
	for {
		select {
		case <-m.quit:
			return
		case k := <-m.requests:
			raw, err := m.pack.ReadPage(k.song, k.number)
			if err != nil {
				m.failed.Store(true)
				diagnostics.Warn("audio", "Amiga music page unreadable; using PC music", "song", k.song, "page", k.number, "error", err)
				return
			}
			slot := k.number % len(m.slots)
			m.slots[slot].Store(&stereoPage{k, raw})
			m.pending[slot].Store(0)
		}
	}
}
func (m *amigaMusic) close()        { close(m.quit); <-m.done }
func (m *amigaMusic) stop()         { m.song = -1; m.current = nil }
func (m *amigaMusic) playing() bool { return m.song >= 0 && !m.failed.Load() }
func (m *amigaMusic) start(song int, repeat, background bool) {
	m.song, m.frame, m.remainder = song, 0, 0
	m.repeat, m.background, m.wrapped, m.finished = repeat, background, false, false
	m.current = nil

	m.request(1)
}
func (m *amigaMusic) request(n int) {
	k := pageKey{m.song, n}
	if n < 0 || n*amigamusic.PageFrames >= m.bounds[m.song].LoopEndFrame || m.warm[k] != nil {
		return
	}
	slot := n % len(m.slots)
	if p := m.slots[slot].Load(); p != nil && p.pageKey == k {
		return
	}
	ticket := int64(1 + n*9 + m.song)
	if !m.pending[slot].CompareAndSwap(0, ticket) {
		return
	}
	select {
	case m.requests <- k:
	default:
		m.pending[slot].Store(0)
	}
}
func (m *amigaMusic) pageAt(frame int) *stereoPage {
	n := frame / amigamusic.PageFrames
	k := pageKey{m.song, n}
	if p := m.current; p != nil && p.pageKey == k {
		return p
	}
	p := m.warm[k]
	if p == nil {
		p = m.slots[n%len(m.slots)].Load()
	}
	if p == nil || p.pageKey != k {
		m.request(n)
		return nil
	}
	m.current = p
	m.request(n + 1)
	return p
}

// A normalized 16-tap windowed sinc for upsampling. Phase accumulation uses
// the exact source/device ratio; table phase rounding never enters the clock.
const taps = 16
const phases = 512

var interpolation = func() (table [phases][taps]float64) {
	for phase := range table {
		var sum float64
		for i := range table[phase] {
			x := float64(i-(taps/2-1)) - float64(phase)/phases
			weight := 1.0
			if x != 0 {
				weight = math.Sin(math.Pi*x) / (math.Pi * x)
			}
			weight *= 0.5 + 0.5*math.Cos(math.Pi*x/(taps/2))
			table[phase][i] = weight
			sum += weight
		}
		for i := range table[phase] {
			table[phase][i] /= sum
		}
	}
	return
}()

func (m *amigaMusic) next() (left, right float64) {
	if m.finished {
		return 0, 0
	}
	b := m.bounds[m.song]
	end := b.FirstCompletionFrame
	if m.repeat {
		end = b.LoopEndFrame
	}
	start := m.frame - (taps/2 - 1)
	kernel := &interpolation[m.remainder*phases/assets.AudioSampleRate]
	// Usually every tap lies in one decoded page.
	p := m.pageAt(m.frame)
	if p == nil {
		m.starved++
		return 0, 0
	}
	index := start - p.number*amigamusic.PageFrames
	if index >= 0 && (index+taps)*4 <= len(p.pcm) && start+taps <= end && (!m.wrapped || start >= b.LoopStartFrame) {
		raw := p.pcm[index*4 : (index+taps)*4]
		for i, w := range kernel {
			left += float64(int16(binary.LittleEndian.Uint16(raw[i*4:]))) * w
			right += float64(int16(binary.LittleEndian.Uint16(raw[i*4+2:]))) * w
		}
	} else {
		for i, w := range kernel {
			f := start + i
			if m.wrapped && f < b.LoopStartFrame {
				f = end - 1 - (b.LoopStartFrame-1-f)%(end-b.LoopStartFrame)
			}
			if f >= end && m.repeat {
				f = b.LoopStartFrame + (f-end)%(end-b.LoopStartFrame)
			}
			f = max(0, min(f, end-1))
			page := m.pageAt(f)
			if page == nil {
				m.starved++
				return 0, 0
			}
			at := (f % amigamusic.PageFrames) * 4
			left += float64(int16(binary.LittleEndian.Uint16(page.pcm[at:]))) * w
			right += float64(int16(binary.LittleEndian.Uint16(page.pcm[at+2:]))) * w
		}
	}
	m.remainder += amigamusic.PlaybackRate
	m.frame += m.remainder / assets.AudioSampleRate
	m.remainder %= assets.AudioSampleRate
	if m.frame >= end {
		switch {
		case m.repeat:
			m.frame = b.LoopStartFrame
			m.wrapped = true
		case m.background:
			m.song = 0
			m.frame = m.bounds[0].LoopStartFrame
			m.repeat = true
			m.wrapped = true
			m.current = nil
		default:
			m.finished = true
		}
	}
	return
}
