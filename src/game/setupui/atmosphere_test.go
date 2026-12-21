package setupui

import (
	"testing"

	"gunship2000-assets/internal/atmosphere"
)

func TestDebugAtmospherePad(t *testing.T) {
	driver := newPadDriver(t)
	u := driver.u
	u.RevealDebug()
	u.open("debug")
	u.Table.Select(settingRow(t, u, "atmospheric_visibility"), 0)
	driver.tap(padA)
	if u.menu != "atmospheric_visibility" {
		t.Fatal(u.menu)
	}
	u.Table.Select(1, 0)
	driver.tap(padA)
	if u.choicePicker == nil {
		t.Fatal("choice picker")
	}
	for range 4 {
		driver.tap(padDown)
	}
	driver.tap(padA)
	if u.Doc.Config.Atmosphere.Force != "Poor" {
		t.Fatal(u.Doc.Config.Atmosphere)
	}
	u.Table.Select(2, 0)
	driver.tap(padA)
	if u.settings[2].Get(&u.Doc.Config) != "Good" || u.Doc.Config.Atmosphere.Force != "Poor" {
		t.Fatal("edit changed force")
	}
	u.Table.Select(3, 0)
	driver.tap(padLeft)
	u.Table.Select(4, 0)
	driver.tap(padRight)
	u.Table.Select(5, 0)
	driver.tap(padRight)
	u.Table.Select(6, 0)
	driver.tap(padA)
	want := atmosphere.Trials()
	want[1] = atmosphere.Profile{Start: 47 * 1024, Full: 73 * 1024, Maximum: 66, Curve: "Linear"}
	if u.Doc.Config.Atmosphere.Independent() != want {
		t.Fatal(u.Doc.Config.Atmosphere)
	}
	u.Table.Select(7, 0)
	driver.tap(padA)
	if u.Doc.Config.Atmosphere.Independent() != atmosphere.Trials() || u.Doc.Config.Atmosphere.Force != "Poor" {
		t.Fatal("profile reset")
	}
	u.Table.Select(8, 0)
	driver.tap(padA)
	if u.Doc.Config.Atmosphere != atmosphere.Defaults() {
		t.Fatal(u.Doc.Config.Atmosphere)
	}
	driver.tap(padB)
	if u.menu != "debug" {
		t.Fatal(u.menu)
	}
}
