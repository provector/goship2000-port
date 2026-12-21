package setupui

import (
	"gunship2000-assets/internal/distance"
	"strings"
	"testing"
)

func TestD2PadDistances(t *testing.T) {
	d := newPadDriver(t)
	u := d.u
	u.home()
	u.open("graphics")
	for _, s := range u.settings {
		if s.ID == "improved_visibility" || s.ID == "object_lod" || s.ID == "vegetation_lod" {
			t.Fatal("debug leak")
		}
	}
	terrain, objects := settingRow(t, u, "terrain_distance"), settingRow(t, u, "object_distance")
	// Include the new starting position, then exercise the entire scale.
	u.Table.Select(terrain, 0)
	for i := 0; i < distance.Extreme; i++ {
		d.tap(padLeft)
	}
	for i := 0; i <= 8; i++ {
		if i > 0 {
			u.Table.Select(terrain, 0)
			d.tap(padRight)
		}
		u.Table.Select(objects, 0)
		for k := 0; k <= i; k++ {
			d.tap(padLeft)
		}
		for j := 0; j <= i; j++ {
			got := u.Doc.Config.Runtime.Distance
			if got.Terrain != i || got.Objects != j {
				t.Fatal(i, j, got)
			}
			cell := u.Table.GetCell(objects, 1).Text
			if !strings.HasPrefix(cell, strings.Repeat("█", j*2)+strings.Repeat("░", 2*(i-j))+strings.Repeat("-", 2*(8-i))+" "+distance.Labels(true)[j]) {
				t.Fatal(i, j, cell)
			}
			d.tap(padRight)
		}
		if u.Doc.Config.Runtime.Distance.Objects != i {
			t.Fatal("object endpoint wrapped")
		}
	}
	d.tap(padLeft)
	u.Table.Select(terrain, 0)
	d.tap(padLeft)
	d.tap(padRight)
	if got := u.Doc.Config.Runtime.Distance; got.Terrain != 8 || got.Objects != 7 {
		t.Fatal(got)
	}
}

func TestDebugLODChoices(t *testing.T) {
	u := uiUI(t)
	u.open("debug")
	for _, id := range []string{"object_lod", "vegetation_lod"} {
		row := settingRow(t, u, id)
		item := u.settings[row]
		if item.Get(&u.Doc.Config) != "Enabled" {
			t.Fatal(id)
		}
		u.Table.Select(row, 0)
		u.activate(row)
		d := u.Doc.Config.Runtime.Distance
		if item.Get(&u.Doc.Config) != "Disabled" || d.DisableImproved || d.DisableObjectLOD != (id == "object_lod") || d.DisableVegetationLOD != (id == "vegetation_lod") {
			t.Fatal(id, d)
		}
		u.activate(row)
	}
}
