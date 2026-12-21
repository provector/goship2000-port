package menus

import (
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/atmosphere"
	"testing"
)

func TestAuroraIntelMatchesMissionRoll(t *testing.T) {
	m := &state.MissionData{World: "ANTC3"}
	m.Conditions.Flags = 512
	v := BriefingView{Mission: m, combinedForecast: true}
	var count int
	for i := range 256 {
		m.ObjectHash = string(rune(i + 1))
		for _, mode := range []string{"Enhanced", "Combined"} {
			w := atmosphere.ModernWeather()
			w.Mode = mode
			cl := missionClimate(m, 512, 0)
			show := cl.layer(m, w, nil, 0).effect == "Aurora"
			if show != (v.outlook() == "Aurora possible.") || show != (cl.layer(m, w, nil, 1234567).effect == "Aurora") {
				t.Fatal(i, mode)
			}
			if show {
				count++
			}
		}
	}
	if count == 0 || count == 512 {
		t.Fatal(count)
	}
}
