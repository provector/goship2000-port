//go:build !headless

package menus

import (
	"path/filepath"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
	"gunship2000-assets/game/configuration"
)

func TestResolutionPreviewTransaction(t *testing.T) {
	for _, pair := range [][2]string{{"320x200", "400x300"}, {"1280x1024", "1600x1200"}} {
		t.Run(pair[0], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, configuration.Filename)
			d, _, err := configuration.Initialize(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Config.Runtime.SetResolution(pair[0]); err != nil {
				t.Fatal(err)
			}
			d.Config.Runtime.PresentationFPS = 37
			if err = d.Save(); err != nil {
				t.Fatal(err)
			}
			disk := func(want string) {
				t.Helper()
				got, err := configuration.LoadAt(path, dir)
				if err != nil {
					t.Fatal(err)
				}
				if got.Config.Runtime.SimulationResolution != want || got.Config.Runtime.PresentationFPS != 37 {
					t.Fatal("saved runtime", got.Config.Runtime)
				}
			}
			original := displayPreferences{runtime: d.Config.Runtime, window: displayWindow{mode: configuration.FullScreen}}
			o := WindowOptions{AppDirectory: dir, InstallDirectory: dir, Runtime: d.Config.Runtime}
			g := &graphicsOptions{draft: original, original: original}
			s := &graphicsWindow{menu: g, mode: configuration.FullScreen}
			press := func(keys ...int32) {
				t.Helper()
				if blocked, msg := s.input(&o, keys, false, false, false, nil); !blocked || msg != "" {
					t.Fatal(blocked, msg)
				}
			}
			// The host may deliver confirmation before the first upload attempt.
			for _, batch := range []bool{false, true} {
				g.draft.runtime.SetFramerate("stepped")
				keys := []int32{rl.KeyRight}
				if batch {
					keys = append(keys, rl.KeyEnter)
				}
				press(keys...)
				if s.menu == nil || s.confirmAfterUpload != batch || g.draft.runtime.SimulationResolution != pair[1] {
					t.Fatal("premature confirmation or wrong size")
				}
				disk(pair[0])
				var fps int32
				if !s.restoreRuntime(&o, func(v int32) { fps = v }) || fps != 37 || s.confirmAfterUpload || g.draft != original || o.Runtime != original.runtime || !g.dirty {
					t.Fatal("rollback", fps, g.draft)
				}
				disk(pair[0])
			}
			press(rl.KeyRight, rl.KeyEscape)
			if s.menu != nil || o.Runtime != original.runtime {
				t.Fatal("cancel")
			}
			disk(pair[0])
			s.menu = g
			press(rl.KeyRight, rl.KeyEnter)
			disk(pair[0])
			if !s.confirmAfterUpload {
				t.Fatal("confirmation not queued")
			}
			if msg := s.confirm(&o); msg != "" || s.menu != nil || s.confirmAfterUpload || o.Runtime.SimulationResolution != pair[1] {
				t.Fatal("retry", msg)
			}
			// A confirmed upload is live, but persistence waits for a safe
			// transition. This case leaves flight without first opening GPS.
			disk(pair[0])
			if s.accepted == nil {
				t.Fatal("confirmation lost before exit")
			}
			if err := s.flush(o, true); err != nil || s.accepted != nil {
				t.Fatal("exit did not save confirmed preferences", err)
			}
			disk(pair[1])
		})
	}
}
