package menus

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/replay"
)

func TestRecordingFirstCauseStopsRecorderOnlyWork(t *testing.T) {
	c := developmentScenarioController(t, "o-short-campaign")
	p := c.Rendering
	r := p.filmRecorder
	r.failRecording("append", os.ErrPermission)
	first := r.Error
	n := r.operationCount()
	ordinal := r.Ordinal
	// Prior pending flush must not create a new pending operation after failure.
	c.filmBeginStep(flight.Timing{}, false, 0, false, nil)
	if r.Pending != nil || r.Ordinal != ordinal || r.operationCount() != n || r.Error != first {
		t.Fatal("recorder continued or lost first cause")
	}
	proposal := campaignNaturalBaseEnd(t, c)
	if _, e := c.SealRecordedFilm(); e == nil {
		t.Fatal("failed recorder returned playable film")
	}
	if c.Debrief == nil || c.Debrief.Pending == nil {
		t.Fatal("recording failure blocked valid result", c.Screen, c.Message)
	}
	ackToLibrary(t, c)
	if c.Store.State().SelectedPilot().Statistics.LastMissionScore != proposal.Score.Score {
		t.Fatal("recording failure lost career")
	}
}

// Optional heavy integration: every byte is emitted by reached production GPS
// keyboard consumers and actual ending. No padding, forged checkpoints or End.
// This stress input is not human continuous-flight acceptance.
func TestLargeP4ProductionRecording(t *testing.T) {
	out := os.Getenv("GS2000_P4_LARGE_OUTPUT")
	if out == "" {
		t.Skip("explicit fresh large-recording output required")
	}
	if e := os.Mkdir(out, 0700); e != nil {
		t.Fatal(e)
	}
	c := renderingController(t)
	c.FilmDirectory = out
	startRendering(t, c)
	jFinishFade(t, c)
	p := c.Rendering
	if e := c.openGPS(); e != nil {
		t.Fatal(e)
	}
	start := time.Now()
	count := 0
	// Block compression stores roughly 90 bytes per GPS tick. Measure
	// stored bytes and keep a separate upper bound on the generation work.
	const target = 70 << 20
	for p.filmRecorder.Spool.Bytes() <= target {
		// Actual independent70Hz write-capable modal updates; keep cursor bounded
		// using real reversal/release and source ramp/filter, not state assignment.
		if count%40 == 0 {
			held := [4]bool{}
			held[(count/40)%2] = true
			if e := c.handleGPS(Actions{SceneDirections: held}); e != nil {
				t.Fatal(e)
			}
		}
		if e := c.tickGPS(); e != nil {
			t.Fatal(e)
		}
		count++
		if p.filmRecorder.Error != "" {
			t.Fatal(p.filmRecorder.Error)
		}
		if count >= 1_000_000 {
			t.Fatal("size target not reached", p.filmRecorder.Spool.Bytes())
		}
	}
	c.closeGPS()
	endFilm(t, c)
	// Detached snapshots are intentionally bounded to 64 MiB. Exercise the
	// same file-backed publication and indexed reader as the film library.
	f, e := c.sealedRecording()
	if e != nil || f == nil {
		t.Fatal("seal", e)
	}
	n, id := f.OperationCount(), f.Header.ID
	if e = (replay.Store{Root: out}).PublishLast(f); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(out, "Last Mission.g2r")
	file, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	size, e := io.Copy(h, file)
	file.Close()
	if e != nil || size <= target || size > 128<<20 {
		t.Fatal("actual framed size", size, e)
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	f, e = replay.OpenFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if f.OperationCount() != n || f.Header.ID != id {
		t.Fatal("reopened film identity changed")
	}
	for _, i := range []int{n - 1, n / 2, 0} {
		if _, err := f.OperationAt(i); err != nil {
			t.Fatal(i, err)
		}
	}
	recordTime := time.Since(start)
	verifyStart := time.Now()
	// Playback has its own ceiling. A lower new-recording setting cannot strand it.
	c.RecordingLimit = 64 << 20
	q, e := NewFilmPlayback(c.Office.Assets, f, configuration.Defaults())
	if e != nil {
		t.Fatal(e)
	}
	for !q.Done {
		if e = q.Step(); e != nil {
			t.Fatal(e)
		}
	}
	rewound, err := RewindFilmPlayback(c.Office.Assets, q, configuration.Defaults())
	if err != nil || rewound.Cursor != 0 {
		t.Fatal("rewind", err)
	}
	if err = rewound.Step(); err != nil {
		t.Fatal(err)
	}
	report, _ := json.MarshalIndent(map[string]any{"bytes": size, "operations": n, "steps": f.End.Steps, "gps_ticks": count, "film_sha256": digest, "record_publish_seconds": recordTime.Seconds(), "playback_seconds": time.Since(verifyStart).Seconds(), "new_recording_limit": int64(c.RecordingLimit), "read_ceiling": replay.MaxBytes, "label": "Reached production keyboard GPS stress and ordinary generated ending; no padding/no invented suffix; not human continuous flight"}, "", "  ")
	if e = os.WriteFile(filepath.Join(out, "result.json"), report, 0600); e != nil {
		t.Fatal(e)
	}
}
