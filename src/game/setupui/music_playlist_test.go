package setupui

import (
	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/internal/setupwindow"
	"path/filepath"
	"testing"
)

func TestPlaylistEditorDraftAndModal(t *testing.T) {
	doc, _, err := configuration.Initialize(filepath.Join(t.TempDir(), configuration.Filename))
	if err != nil {
		t.Fatal(err)
	}
	doc.Config.Audio.SetAllMusic(configuration.EditionAmiga)
	u := New(doc)
	repeat := tcell.NewEventKey(setupwindow.RepeatSpace, ' ', 0)
	if e := u.handleKey(repeat); e == nil || e.Key() != tcell.KeyRune || e.Rune() != ' ' {
		t.Fatal("ordinary repeated space lost")
	}
	u.open("sound")
	r := settingRow(t, u, "music_playlist")
	u.Table.Select(r, 0)
	u.activate(r)
	// Even without assets the saved choice survives, and explicit PC works.
	row := firstTrackRow + 2
	u.Table.Select(row, 0)
	if u.handleKey(repeat) != nil || u.handleKey(tcell.NewEventKey(tcell.KeyRune, ' ', 0)) == nil {
		t.Fatal("playlist must receive only fresh Space")
	}
	u.padCommand(padA, nil)
	if u.playlist.draft.MusicSource(0x19) != configuration.EditionPC || doc.Config.Audio.MusicSource(0x19) != configuration.EditionAmiga {
		t.Fatal("draft isolation")
	}
	u.padCommand(padB, nil)
	if !u.popup {
		t.Fatal("unsaved modal missing")
	}
	u.widgetKey(tcell.KeyEnter)
	if u.popup || u.playlist == nil {
		t.Fatal("default Cancel lost draft")
	}
	u.back()
	u.widgetKey(tcell.KeyLeft)
	u.widgetKey(tcell.KeyEnter)
	if u.playlist != nil || doc.Config.Audio.MusicSource(0x19) != configuration.EditionAmiga {
		t.Fatal("discard")
	}
	u.activate(r)
	u.Table.Select(row, 0)
	u.widgetKey(tcell.KeyEnter)
	u.activate(len(u.settings) - 1)
	if doc.Config.Audio.MusicSelection() != "custom" {
		t.Fatal("save")
	}
	old, err := configuration.Load(doc.Path)
	if err != nil || old.Config.Audio.MusicSelection() != configuration.EditionPC {
		t.Fatal("draft published", err)
	}
	u.activate(r)
	u.back()
	if u.popup || u.menu != "sound" {
		t.Fatal("unchanged prompt")
	}
}
