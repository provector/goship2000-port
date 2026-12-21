package setupui

import (
	"gunship2000-assets/internal/atmosphere"
	"testing"
)

func TestWeatherSetupEditor(t *testing.T) {
	driver := newPadDriver(t)
	u := driver.u
	u.RevealDebug()
	u.open("atmospheric_visibility")
	u.Doc.Config.GPU.Weather = atmosphere.Original()
	selectID := func(id string) { u.Table.Select(settingRow(t, u, id), 0) }
	selectID("weather_mode")
	driver.tap(padA)
	selectID("weather_intensity")
	driver.tap(padLeft)
	selectID("weather_effect")
	driver.tap(padA)
	selectID("weather_speed")
	driver.tap(padRight)
	w := u.Doc.Config.GPU.Weather
	if w.Mode != "Enhanced" || w.Gains("Rain") != [4]int{196, 200, 160, 160} || w.Gains("Storm") != [4]int{200, 200, 160, 163} || w.Force != "Automatic" {
		t.Fatal(w)
	}
	selectID("weather_reset")
	driver.tap(padA)
	w = u.Doc.Config.GPU.Weather
	if w.Gains("Rain")[0] != 196 || w.Gains("Storm")[3] != 160 {
		t.Fatal(w)
	}
}
