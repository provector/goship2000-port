package setupwindow

import (
	"fmt"
	"github.com/ebitengine/purego"
	"gunship2000-assets/internal/sdlruntime"
)

// SETUP already owns SDL video. Open only its optional queued audio output;
// the production mixer supplies interleaved stereo PCM, without Go callbacks.
type PreviewAudio struct {
	lib         uintptr
	device      uint32
	queued      func(uint32) uint32
	write       func(uint32, *float32, uint32) int32
	closeDevice func(uint32)
	quit        func(uint32)
	lastError   func() string
}
type audioSpec struct {
	Rate               int32
	Format             uint16
	Channels, Silence  uint8
	Samples, Padding   uint16
	Size               uint32
	Callback, Userdata uintptr
}

func OpenPreviewAudio(rate int) (*PreviewAudio, error) {
	lib, err := sdlruntime.Open()
	if err != nil {
		return nil, err
	}
	p := &PreviewAudio{lib: lib}
	var init func(uint32) int32
	var open func(uintptr, int32, *audioSpec, uintptr, int32) uint32
	var pause func(uint32, int32)
	for _, f := range []struct {
		name string
		dst  any
	}{
		{"InitSubSystem", &init}, {"QuitSubSystem", &p.quit}, {"GetError", &p.lastError},
		{"OpenAudioDevice", &open}, {"CloseAudioDevice", &p.closeDevice}, {"PauseAudioDevice", &pause},
		{"QueueAudio", &p.write}, {"GetQueuedAudioSize", &p.queued},
	} {
		address, err := sdlruntime.Symbol(lib, "SDL_"+f.name)
		if err != nil {
			sdlruntime.Close(lib)
			return nil, err
		}
		purego.RegisterFunc(f.dst, address)
	}
	const audio = 0x10
	if init(audio) != 0 {
		err := fmt.Errorf("initialize audio: %s", p.lastError())
		sdlruntime.Close(lib)
		return nil, err
	}
	spec := audioSpec{Rate: int32(rate), Format: 0x8120, Channels: 2, Samples: 1024}
	p.device = open(0, 0, &spec, 0, 0)
	if p.device == 0 {
		err := fmt.Errorf("open audio device: %s", p.lastError())
		p.quit(audio)
		sdlruntime.Close(lib)
		return nil, err
	}
	pause(p.device, 0)
	return p, nil
}
func (p *PreviewAudio) Queued() int { return int(p.queued(p.device)) }
func (p *PreviewAudio) Write(pcm []float32) error {
	if p.write(p.device, &pcm[0], uint32(4*len(pcm))) != 0 {
		return fmt.Errorf("queue audio: %s", p.lastError())
	}
	return nil
}
func (p *PreviewAudio) Close() { p.closeDevice(p.device); p.quit(0x10); sdlruntime.Close(p.lib) }
