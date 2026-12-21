package setupui

import (
	"fmt"
	"path/filepath"

	"github.com/rivo/tview"
	"gunship2000-assets/game/configuration"
)

// The two original startup owners have no Amiga counterpart.
type playlistEntry struct {
	configuration.MusicEvent
	owner string
}

var playlistEntries = func() []playlistEntry {
	entries := []playlistEntry{
		{MusicEvent: configuration.MusicEvent{Label: "Publisher logo", Help: "Original publisher animation. PC music only."}, owner: "logo"},
		{MusicEvent: configuration.MusicEvent{Label: "Title and credits", Help: "Original introduction and credits. PC music only."}, owner: "title"},
	}
	for _, event := range configuration.MusicEvents {
		entry := playlistEntry{MusicEvent: event, owner: "debrief"}
		if event.Event == configuration.OfficeMusic {
			entry.owner = "office"
		}
		entries = append(entries, entry)
	}
	return entries
}()

const firstTrackRow = 3

type playlistEditor struct {
	draft      configuration.AudioEditions
	previewRow int
	playing    bool
}

func playlistTrack(row int) (playlistEntry, bool) {
	i := row - firstTrackRow
	if i < 0 || i >= len(playlistEntries) {
		return playlistEntry{}, false
	}
	return playlistEntries[i], true
}
func (u *UI) openPlaylist() {
	u.refreshAmigaAvailability()
	u.playlist = &playlistEditor{draft: u.Doc.Config.Audio.AudioEditions, previewRow: -1}
	u.menu = "playlist"
	u.App.EnableMouse(true)
	u.Table.Clear().SetTitle("MUSIC PLAYLIST - DRAFT")
	namedColumns(u.Table, []string{"Music event", "Source"})
	u.settings = []Setting{{Kind: "disabled"}, {Kind: "disabled"}, {ID: "back", Kind: "back"}}
	u.Table.SetCell(2, 0, cc("<-- Back", true))
	for i, entry := range playlistEntries {
		r := firstTrackRow + i
		u.settings = append(u.settings, Setting{ID: entry.ID, Kind: "track"})
		u.Table.SetCell(r, 0, cc(entry.Label, true))
		u.trackRow(r)
	}
	save := len(u.settings)
	u.settings = append(u.settings, Setting{Kind: "save"})
	u.Table.SetCell(save, 0, cc("<Save>", true))
	u.body(u.Table)
	u.App.SetFocus(u.Table)
	u.Table.Select(2, 0)
	u.playlistHelp(2)
}
func (u *UI) trackRow(row int) {
	entry, ok := playlistTrack(row)
	if !ok {
		return
	}
	source := "PC (AdLib)"
	if u.playlist.draft.MusicSource(entry.Event) == configuration.EditionAmiga {
		source = "Amiga"
		if !u.amiga.music.valid {
			source += " (unavailable)"
		}
	}
	u.Table.SetCell(row, 1, cc(source, true).SetTextColor(white))
}
func (u *UI) playlistHelp(row int) {
	entry, ok := playlistTrack(row)
	text := "Return to SOUND. Save keeps edits for this SETUP session."
	if ok {
		text = entry.Label + "\n" + entry.Help
		if entry.Event != 0 && !u.amiga.music.valid {
			text += "\nAmiga music unavailable. Check Amiga Installation and Rebuild Assets."
		}
		if u.playlist.previewRow == row {
			if u.playlist.playing {
				text += "\nPlaying preview."
			} else {
				text += "\nLoading preview..."
			}
		}
	}
	u.Help.SetText(tview.Escape(text))
}
func (u *UI) playlistFooter() string {
	action := "Preview"
	if u.playlist.previewRow >= 0 {
		action = "Stop"
	}
	if u.pad.hints {
		return "A Change   X " + action + "   B Back   Start Save"
	}
	return "Enter Change   Space " + action + " (click)   Esc Back"
}
func (u *UI) activatePlaylist(row int) {
	if row == 2 {
		u.playlistBack()
		return
	}
	if row == len(u.settings)-1 {
		u.finishPlaylist(true)
		return
	}
	entry, ok := playlistTrack(row)
	if !ok {
		return
	}
	edition := configuration.EditionAmiga
	if u.playlist.draft.MusicSource(entry.Event) == edition {
		edition = configuration.EditionPC
	}
	u.setTrackSource(row, edition)
}
func (u *UI) setTrackSource(row int, source configuration.AudioEdition) {
	e, ok := playlistTrack(row)
	if !ok || e.Event == 0 || u.playlist.draft.MusicSource(e.Event) == source {
		return
	}
	u.refreshAmigaAvailability()
	if source == configuration.EditionAmiga && !u.amiga.music.valid {
		u.playlistHelp(row)
		return
	}
	restart := u.playlist.previewRow == row
	u.stopPreview()
	u.playlist.draft.SetMusicSource(e.Event, source)
	u.trackRow(row)
	u.playlistHelp(row)
	if restart {
		u.togglePreview()
	}
}
func (u *UI) finishPlaylist(save bool) {
	u.stopPreview()
	if save {
		u.Doc.Config.Audio.Music = u.playlist.draft.Music
		u.Doc.Config.Audio.Playlist = u.playlist.draft.Playlist
	}
	u.playlist = nil
	u.open("sound")
}
func (u *UI) playlistBack() {
	u.stopPreview()
	for _, e := range configuration.MusicEvents {
		if u.playlist.draft.MusicSource(e.Event) != u.Doc.Config.Audio.MusicSource(e.Event) {
			m := unsavedChangesModal()
			m.SetDoneFunc(func(i int, _ string) {
				u.closePopup()
				if i == 0 || i == 1 {
					u.finishPlaylist(i == 0)
				}
			})
			u.playlistModal(m)
			return
		}
	}
	u.finishPlaylist(false)
}
func (u *UI) playlistModal(m *tview.Modal) {
	m.SetBackgroundColor(amber).SetTextColor(yellow).SetButtonBackgroundColor(blue)
	u.overlay(m, 62, 8)
}
func (u *UI) confirmPlaylistSave() {
	u.stopPreview()
	m := tview.NewModal().SetText("Keep this music playlist in this SETUP session?").AddButtons([]string{"Cancel", "Save draft"})
	m.SetDoneFunc(func(i int, _ string) {
		u.closePopup()
		if i == 1 {
			u.finishPlaylist(true)
		}
	})
	u.playlistModal(m)
}
func (u *UI) togglePreview() {
	row, _ := u.Table.GetSelection()
	entry, ok := playlistTrack(row)
	if !ok {
		return
	}
	if u.playlist.previewRow == row {
		u.stopPreview()
		return
	}
	c := u.Doc.Config
	if !c.MusicEnabled || c.MusicVolume == 0 || c.Audio.MusicMode == configuration.MusicOff {
		u.message("Music is muted. Enable music or raise Music Volume in SOUND.")
		return
	}
	source := u.playlist.draft.MusicSource(entry.Event)
	if source == configuration.EditionAmiga {
		u.refreshAmigaAvailability()
		if !u.amiga.music.valid {
			u.message("Amiga music pack unavailable. Check Amiga Installation and Rebuild Assets.")
			return
		}
	}
	u.playlist.previewRow = row
	u.playlist.playing = false
	u.preview.start(previewRequest{entry: entry, source: source, dir: configuration.Relative(u.Doc.InstallDirectory(), c.Assets), data: filepath.Dir(u.Doc.Path), volume: float64(c.MusicVolume) / 100}, u.wakePreview)
	u.playlistHelp(row)
	u.refreshFooter()
}
func (u *UI) stopPreview() {
	if u.playlist == nil || u.playlist.previewRow < 0 {
		return
	}
	u.preview.stop()
	u.playlist.previewRow = -1
	u.playlist.playing = false
	row, _ := u.Table.GetSelection()
	u.playlistHelp(row)
	u.refreshFooter()
}
func (u *UI) pollPreview() {
	if u.playlist == nil || u.playlist.previewRow < 0 {
		return
	}
	for {
		select {
		case result := <-u.preview.results:
			if result.ready {
				u.playlist.playing = true
				u.playlistHelp(u.playlist.previewRow)
				continue
			}
			u.stopPreview()
			if result.err != nil {
				u.message(fmt.Sprintf("Music preview: %v", result.err))
			}
			return
		default:
			return
		}
	}
}
