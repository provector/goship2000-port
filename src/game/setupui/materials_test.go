package setupui

import "testing"

func TestGraphicsPatternMotion(t *testing.T) {
	driver := newPadDriver(t)
	u := driver.u
	u.open("graphics")
	row := settingRow(t, u, "pattern_motion")
	if row != settingRow(t, u, "adapter")+1 || u.text("pattern_motion").Label != "Memory Pattern" {
		t.Fatal(row, u.text("pattern_motion"))
	}
	u.Table.Select(row, 0)
	rt := u.Doc.Config.Runtime
	if u.Doc.Config.GPU.PatternIndex() != 1 {
		t.Fatal("not Wind Cycle")
	}
	for _, want := range []string{"Software Replica", "Wind Cycle", "Software Replica"} {
		driver.tap(padRight)
		if u.Doc.Config.GPU.PatternMotion != want {
			t.Fatal(want, u.Doc.Config.GPU)
		}
	}
	driver.tap(padLeft)
	if u.Doc.Config.GPU.PatternIndex() != 1 || u.Doc.Config.Runtime != rt {
		t.Fatal("pattern changed runtime options")
	}
	u.RevealDebug()
	u.open("debug")
	for _, s := range u.settings {
		if s.ID == "materials" || s.ID == "pattern_motion" {
			t.Fatal(s.ID)
		}
	}
}
