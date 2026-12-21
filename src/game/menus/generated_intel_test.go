package menus

import (
	"bytes"
	s "gunship2000-assets/game/state"
	"strings"
	"testing"
)

func TestGeneratedIntelForecastPaper(t *testing.T) {
	for _, tc := range []struct {
		th   s.Theatre
		seed int64
		want string
	}{
		{s.TheatreCentralEurope, 4, "Snow showers possible."}, {s.TheatreCentralEurope, 69, "Ground fog possible."}, {s.TheatrePhilippines, 69, "Ground fog. Rain possible."}, {s.TheatrePhilippines, 20, "Storms possible."}, {s.TheatrePersianGulf, 12, "Sandstorms possible."}, {s.TheatreAntarctica, 5, "Aurora possible."}, {s.TheatreCentralEurope, 5, ""},
	} {
		c := missionController(t)
		next := c.Store.State()
		q := next.SelectedPilot()
		q.Theatre = tc.th
		q.Rank = s.RankCaptain
		q.MissionType = s.MissionSingle
		q.LegacyRaw[0x5b] = 255
		if err := c.Store.Commit(next); err != nil {
			t.Fatal(err)
		}
		if err := c.RefreshOffice(); err != nil {
			t.Fatal(err)
		}
		c.MissionSeed = &tc.seed
		c.FadeMilliseconds = 0
		readyMission(t, c)
		v := c.Mission.View
		v.forecastClear = false
		v.combinedForecast = true
		v.SetPaper(1)
		txt := v.IntelligenceText()
		if v.outlook() != tc.want || strings.Contains(txt, " Local ") || tc.want != "" && !strings.Contains(txt, "\n"+tc.want+"\n\n") {
			t.Errorf("forecast %s %d: %s", tc.th, tc.seed, txt)
		}
		frame := v.PaperFrame(1)
		// The generated climate is internal. Extreme values must leave all paper pixels untouched.
		f := v.forecast
		v.forecast.windKnots += 10
		v.forecast.temperatureC -= 31
		if !bytes.Equal(frame, v.PaperFrame(1)) || txt != v.IntelligenceText() {
			t.Errorf("local values changed S-2 %s", tc.want)
		}
		v.forecast = f
		if tc.want != "" {
			v.forecast.effect = ""
			if bytes.Equal(frame, v.PaperFrame(1)) {
				t.Fatal("missing forecast ink", tc.want)
			}
			v.forecast = f
		}
		v.combinedForecast = false
		if v.outlook() != "" {
			t.Fatal("historical forecast leak")
		}
	}
}
