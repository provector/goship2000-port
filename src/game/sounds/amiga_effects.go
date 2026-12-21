package sounds

import (
	"fmt"
	"math/bits"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

// One stereo-positioned effect occupies one slot. Music, speech and the
// player rotor have their own lifetimes and do not enter this pool.
const effectCapacity = 8

type effectScope uint8

const (
	flightEffect effectScope = iota
	menuEffect
	introEffect
)

type effectWave struct {
	data   []byte
	frames int // zero for owner-controlled loops
}

type effectVoice struct {
	formation            bool // Counts outgoing gain ramps toward the two-aircraft limit.
	active, continuous   bool
	scope                effectScope
	owner, row, priority int
	order                uint64
	remaining            int
	left, right          int
	blastPosition        [3]int32
	blastSides           uint8 // Sides admitted at onset, retained until the tail expires.
	pcm                  []int16
	wave                 []byte
	index, period, held  int
	phase                int64
	// A short gain ramp only on environmental level transitions avoids steps
	// when the listener changes view or an aircraft enters/leaves range.
	ramp           int
	levelL, levelR int
	releasing      bool
}

type EffectStatus struct {
	Active, Peak                          int
	Started, Replaced, Dropped, Completed uint64
}

type introAttack struct {
	program int
	frame   uint64
}

type amigaEffects struct {
	landing landingBursts
	front   [46][]int16
	flight  [33]effectWave
	voices  [effectCapacity]effectVoice
	mask    uint8
	frame   uint64
	attacks [3]introAttack // All attacks in the fixed title sequence.
	pending int
	status  EffectStatus
}

func newAmigaEffects(bank *amigaaudio.Prepared, ordinary bool) (*amigaEffects, error) {
	f := new(amigaEffects)
	if bank == nil || bank.Manifest.PALClock != 3546895 {
		return nil, fmt.Errorf("invalid Amiga effect bank")
	}
	if ordinary {
		for _, j := range [...]int{0, 1, 2, 3, 4, 5, 6, 7, 25, 45} {
			clip, err := bank.RenderFrontEffect(j, assets.AudioSampleRate)
			if err != nil {
				return nil, err
			}
			f.front[j] = clip
		}
	}
	for _, j := range [...]int{0, 1, 17, 19, 21, 22, 30, 31, 32} {
		if j != 0 && !ordinary {
			continue
		}
		if j >= len(bank.Manifest.Flight) {
			return nil, fmt.Errorf("missing flight effect %d", j)
		}
		d := bank.Manifest.Flight[j]
		for _, s := range bank.Manifest.Samples {
			if s.ID != d.Sample {
				continue
			}
			var pool []byte
			switch s.Pool {
			case "fe_snd.bin":
				pool = bank.FrontBank
			case "flight.s8":
				pool = bank.FlightPCM
			}
			if s.Length <= 0 || s.Length != d.Words*2 || s.PoolOffset < 0 || s.PoolOffset > len(pool)-s.Length {
				break
			}
			// Copy only these short ranges; initialization may now free the full bank.
			f.flight[j].data = append([]byte(nil), pool[s.PoolOffset:s.PoolOffset+s.Length]...)
			if d.StopCount > 0 {
				// CIA-B latch 0x2b4c reloads on underflow, one E-clock later.
				f.flight[j].frames = int((int64(d.StopCount)*0x2b4d*assets.AudioSampleRate + 709379/2) / 709379)
			}
			break
		}
		if f.flight[j].data == nil {
			return nil, fmt.Errorf("missing Amiga effect waveform %d", j)
		}
	}
	return f, nil
}

func (p *AudioPlayer) effectsReadyLocked() bool {
	return p.fx != nil && p.prefs.Editions.Effects == configuration.EditionAmiga
}
func (p *AudioPlayer) menuEffectsReadyLocked() bool {
	return p.fx != nil && p.prefs.Editions.MenuSource() == configuration.EditionAmiga
}
func (p *AudioPlayer) effectsAudibleLocked() bool {
	return p.effectsEnabled && !p.effectsPaused && !p.deviceKnownUnavailable && !p.closed
}

func (f *amigaEffects) remove(i int) {
	f.mask &^= 1 << i
	f.voices[i] = effectVoice{}
	f.status.Active--
}

func (f *amigaEffects) clear(scope effectScope) {
	if f == nil {
		return
	}
	for i := range f.voices {
		if f.voices[i].active && f.voices[i].scope == scope {
			f.remove(i)
		}
	}
	if scope == flightEffect {
		f.landing = landingBursts{}
	}
	if scope == introEffect {
		f.pending = 0
	}
}

func (f *amigaEffects) reset() {
	if f == nil {
		return
	}
	f.landing = landingBursts{}
	f.voices = [effectCapacity]effectVoice{}
	f.mask, f.pending, f.status.Active = 0, 0, 0
}

// Equal-priority and equal-gain requests preserve the existing sound. When
// another voice must give way, retain the closest-to-completion one-shot.
func lessValuable(a, b *effectVoice) bool {
	if a.priority != b.priority {
		return a.priority < b.priority
	}
	ga, gb := max(a.left, a.right), max(b.left, b.right)
	if ga != gb {
		return ga < gb
	}
	if a.continuous != b.continuous {
		return a.continuous
	}
	if a.remaining != b.remaining {
		return a.remaining > b.remaining
	}
	return a.order > b.order
}

func (f *amigaEffects) start(v effectVoice) bool {
	slot := bits.TrailingZeros8(^f.mask)
	if slot == effectCapacity {
		victim := 0
		for i := 1; i < len(f.voices); i++ {
			if lessValuable(&f.voices[i], &f.voices[victim]) {
				victim = i
			}
		}
		old := &f.voices[victim]
		if old.priority > v.priority || (old.priority == v.priority && max(old.left, old.right) >= max(v.left, v.right)) {
			f.status.Dropped++
			return false
		}
		f.status.Replaced++
		slot = victim
	} else {
		f.status.Active++
		f.status.Peak = max(f.status.Peak, f.status.Active)
	}
	f.status.Started++
	v.order = f.status.Started
	v.active = true
	f.voices[slot] = v
	f.mask |= 1 << slot
	return true
}

func (p *AudioPlayer) playFrontEffectLocked(program int) bool {
	if !p.menuEffectsReadyLocked() || program < 0 || program >= 8 {
		return false
	}
	if p.effectsAudibleLocked() {
		// Approximately -3 dB per side preserves the power of the original
		// single-side signal when moving an ordinary menu sound to the center.
		f := p.fx
		f.start(effectVoice{scope: menuEffect, row: program, pcm: f.front[program], remaining: len(f.front[program]), left: 707, right: 707, priority: 5})
	}
	return true
}

func (p *AudioPlayer) PlayIntroEffect(program, delayFrames int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if (program != 25 && program != 45) || !p.menuEffectsReadyLocked() || !p.effectsAudibleLocked() {
		return
	}
	f := p.fx
	if f.pending < len(f.attacks) {
		f.attacks[f.pending] = introAttack{program, f.frame + uint64(max(0, delayFrames))}
		f.pending++
	}
}
func (p *AudioPlayer) stopIntroEffectsLocked() { p.fx.clear(introEffect) }
func (p *AudioPlayer) StopIntroEffects() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopIntroEffectsLocked()
}

func (p *AudioPlayer) stopEffectOwnerLocked(owner int) {
	if owner == 0 || p.fx == nil {
		return
	}
	for i := range p.fx.voices {
		v := &p.fx.voices[i]
		if !v.active || v.scope != flightEffect || v.owner != owner {
			continue
		}
		if v.continuous {
			if !v.releasing {
				v.left, v.right, v.ramp, v.releasing = 0, 0, effectRampFrames, true
			}
		} else {
			p.fx.remove(i)
		}
	}
}
func (p *AudioPlayer) ResetFlightEffectVoices() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fx.clear(flightEffect)
}

const effectRampFrames = 64 // 1.29 ms at the mixer rate

// A stable nonzero owner permits positional/period updates without resetting
// DMA. Zero-owner events are independent, including simultaneous explosions.
func (p *AudioPlayer) flightEffectLocked(row, owner, period, left, right, priority int, continuous bool) bool {
	f := p.fx
	if f == nil || row < 0 || row >= len(f.flight) || f.flight[row].data == nil || period < 124 || period > 65535 || !p.effectsAudibleLocked() {
		return false
	}
	w := f.flight[row]
	if continuous != (w.frames == 0) {
		return false
	}
	left, right = min(64, max(0, left)), min(64, max(0, right))
	if left == 0 && right == 0 {
		if continuous {
			p.stopEffectOwnerLocked(owner)
		}
		return false
	}
	if owner != 0 {
		for i := range f.voices {
			v := &f.voices[i]
			if !v.active || v.scope != flightEffect || v.owner != owner {
				continue
			}
			if continuous && row == 1 && v.row == 22 {
				return false
			} // release head owns the tracked slot first
			if continuous && v.continuous && v.row == row {
				if v.left != left || v.right != right {
					v.ramp = effectRampFrames
				}
				v.left, v.right, v.period, v.releasing = left, right, period, false
				return true
			}
			// Row 21 already repeats its waveform for one timed burst.
			// Like a warning, let it finish without retriggering its timer.
			if v.row == row && (row == 21 || row == 31 || row == 32) {
				return true
			}
			f.remove(i)
			break
		}
	}
	v := effectVoice{scope: flightEffect, row: row, owner: owner, wave: w.data, period: period, left: left, right: right, remaining: w.frames, continuous: continuous, priority: priority}
	if continuous {
		v.ramp = effectRampFrames
	}
	return f.start(v)
}

func (f *amigaEffects) attacksDue() {
	for f.pending > 0 && f.attacks[0].frame <= f.frame {
		a := f.attacks[0]
		f.pending--
		copy(f.attacks[:f.pending], f.attacks[1:f.pending+1])
		for i := range f.voices {
			if f.voices[i].active && f.voices[i].scope == introEffect {
				f.remove(i)
			}
		}
		// Original captured left/right relationship from the accepted single-impact
		// comparison, in thousandths. Each subsequent attack replaces the old tail.
		f.start(effectVoice{scope: introEffect, row: a.program, pcm: f.front[a.program], remaining: len(f.front[a.program]), left: 930, right: 215, priority: 10})
	}
}

func (f *amigaEffects) sample() (int, int) {
	if f.landing.next != 0 && f.frame >= f.landing.due {
		f.landingBurst()
	}
	if f.pending > 0 {
		f.attacksDue()
	}
	f.frame++
	left, right := 0, 0
	for mask := f.mask; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros8(mask)
		v := &f.voices[i]
		if v.scope != flightEffect {
			x := int(v.pcm[v.index])
			v.index++
			left += x * v.left / 1000
			right += x * v.right / 1000
		} else {
			if v.phase <= 0 {
				v.held = int(int8(v.wave[v.index])) * 2
				v.index++
				if v.index == len(v.wave) {
					v.index = 0
				}
				v.phase += int64(v.period) * assets.AudioSampleRate
			}
			v.phase -= 3546895
			if v.continuous {
				if v.ramp > 0 {
					v.levelL += (v.left*256 - v.levelL) / v.ramp
					v.levelR += (v.right*256 - v.levelR) / v.ramp
					v.ramp--
				}
				left += v.held * v.levelL / 256
				right += v.held * v.levelR / 256
				if v.releasing && v.ramp == 0 {
					f.remove(i)
				}
				continue
			}
			left += v.held * v.left
			right += v.held * v.right
		}
		v.remaining--
		if v.remaining == 0 {
			f.remove(i)
			f.status.Completed++
		}
	}
	return left, right
}
