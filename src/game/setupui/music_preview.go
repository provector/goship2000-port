package setupui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/sounds"
	"gunship2000-assets/internal/setupwindow"
)

type previewRequest struct {
	entry     playlistEntry
	source    configuration.AudioEdition
	dir, data string
	volume    float64
	ctx       context.Context
	results   chan previewResult
}
type previewResult struct {
	ready bool
	err   error
}
type previewWorker struct {
	requests chan previewRequest
	done     chan struct{}
	cancel   context.CancelFunc
	results  <-chan previewResult
}

func (u *UI) wakePreview() { u.App.QueueEvent(tcell.NewEventKey(setupwindow.UIRefreshKey, 0, 0)) }
func (w *previewWorker) start(r previewRequest, wake func()) {
	w.stop()
	if w.requests == nil {
		w.requests = make(chan previewRequest, 1)
		w.done = make(chan struct{})
		go func() {
			defer close(w.done)
			for job := range w.requests {
				if job.ctx.Err() != nil {
					continue
				}
				notify := func(result previewResult) {
					if job.ctx.Err() == nil {
						job.results <- result
						wake()
					}
				}
				err := playPreview(job, func() { notify(previewResult{ready: true}) })
				notify(previewResult{err: err})
			}
		}()
	}
	r.ctx, w.cancel = context.WithCancel(context.Background())
	r.results = make(chan previewResult, 2)
	w.results = r.results
	// Replace a pending selection that was cancelled before loading began.
	select {
	case <-w.requests:
	default:
	}
	w.requests <- r
}
func (w *previewWorker) stop() {
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	w.results = nil
}
func (w *previewWorker) close() {
	w.stop()
	if w.requests != nil {
		close(w.requests)
		<-w.done
		w.requests = nil
	}
}
func playPreview(r previewRequest, ready func()) error {
	// SDL reports errors per thread. Device and subsystem lifetime belong to
	// this one worker, which serializes switches and never calls into tview.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a, err := assets.LoadAudioAssets(r.dir)
	if err != nil {
		return err
	}
	a.AmigaMusicPath = filepath.Join(r.data, amigamusic.PackName)
	packPath := filepath.Join(r.dir, "audio.g2pak")
	if r.source == configuration.EditionAmiga {
		packPath = a.AmigaMusicPath
	}
	before, _ := os.Stat(packPath)
	if r.ctx.Err() != nil {
		return nil
	}
	prefs := sounds.DefaultAudioPreferences()
	prefs.MusicVolume = r.volume
	prefs.Editions.SetAllMusic(r.source)
	player, err := sounds.NewAudioPlayer(a, prefs)
	if err != nil {
		return err
	}
	defer player.Stop()
	if err = player.StartMusicPreview(r.entry.owner, r.entry.Event, r.source); err != nil {
		return err
	}
	if r.ctx.Err() != nil {
		return nil
	}
	device, err := setupwindow.OpenPreviewAudio(assets.AudioSampleRate)
	if err != nil {
		return err
	}
	defer device.Close()
	ready()
	var block [1024 * 2]float32
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	checkPack := time.Now().Add(time.Second)
	for {
		if r.ctx.Err() != nil {
			return nil
		}
		if before != nil && time.Now().After(checkPack) {
			info, err := os.Stat(packPath)
			if err != nil || !os.SameFile(info, before) || info.Size() != before.Size() || info.ModTime() != before.ModTime() {
				return fmt.Errorf("prepared music changed during preview")
			}
			checkPack = time.Now().Add(time.Second)
		}
		active, err := player.MusicPreviewActive(r.source)
		if err != nil {
			return err
		}
		queued := device.Queued()
		if !active && queued == 0 {
			return nil
		}
		if active && queued < 2*len(block)*4 {
			player.RenderStereo(block[:], len(block)/2)
			if _, err = player.MusicPreviewActive(r.source); err != nil {
				return err
			}
			if err = device.Write(block[:]); err != nil {
				return err
			}
			continue
		}
		select {
		case <-r.ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
