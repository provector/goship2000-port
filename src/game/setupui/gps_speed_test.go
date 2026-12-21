package setupui

import (
	"github.com/gdamore/tcell/v2"
	"gunship2000-assets/game/configuration"
	"path/filepath"
	"testing"
)

func TestGPSCursorSpeedNavigation(t *testing.T) {
	doc, _, err := configuration.Initialize(filepath.Join(t.TempDir(), configuration.Filename))
	if err != nil {
		t.Fatal(err)
	}
	u := New(doc)
	u.open("settings")
	for i, s := range u.settings {
		if s.ID != "gps_divisor" {
			continue
		}
		u.Table.Select(i, 0)
		key := func(k tcell.Key) *tcell.EventKey { return u.Table.GetInputCapture()(tcell.NewEventKey(k, 0, 0)) }
		before := doc.Config.Runtime.GPSSpeed()
		if key(tcell.KeyDown) == nil || key(tcell.KeyUp) == nil {
			t.Fatal("GPS speed traps selection")
		}
		if key(tcell.KeyRight) != nil || doc.Config.Runtime.GPSSpeed() != before+1 {
			t.Fatal("speed increment")
		}
		key(tcell.KeyHome)
		if doc.Config.Runtime.GPSSpeed() != 1 {
			t.Fatal("min")
		}
		key(tcell.KeyEnd)
		if doc.Config.Runtime.GPSSpeed() != 16 {
			t.Fatal("max")
		}
		return
	}
	t.Fatal("missing GPS Cursor Speed")
}
