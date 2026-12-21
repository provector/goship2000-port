package menus

import (
	"gunship2000-assets/game/flight"
	r "gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/atmosphere"
	"testing"
	"time"
)

func TestWeatherBandsAndForecast(t *testing.T) {
	for _, v := range []float64{0, 9.999, 10, 19.999, 20, 29.999, 30, 39.999, 40, 49.999, 50, 100} {
		idx := min(5, int(v/10))
		for _, region := range []string{"EURO", "PHIL", "ANTC", "GULF"} {
			c := climate{region: region, windKmh: v, temperatureC: 35, visibility: r.Poor, reduced: true}
			want := "Rain"
			switch region {
			case "PHIL":
				if v >= 30 {
					want = "Storm"
				}
			case "ANTC":
				want = "Snow"
				if v >= 30 {
					want = "Blizzard"
				}
			case "GULF":
				want = ""
				if v >= 30 {
					want = "Sandstorm"
				}
			}
			speed := [3]float32{.9, 1, 1.1}[idx%3]
			if region == "EURO" && v >= 20 {
				speed = 1.1
			}
			if region == "GULF" {
				speed = 1
			}
			if c.possible() != want || fallRate(want, v) != speed {
				t.Fatalf("%+v got %s at %g", c, c.possible(), fallRate(want, v))
			}
		}
	}
	for _, wind := range []float64{0, 1.852, 45} {
		for _, temp := range []float64{-1, 0, 0.001, 4, 4.001, 5} {
			c := climate{region: "EURO", temperatureC: temp, windKmh: wind, reduced: true}
			want := "Rain"
			if temp <= 0 {
				want = "Snow"
			}
			if wind == 0 && temp >= 0 && temp <= 4 {
				want = "Fog"
			}
			if c.possible() != want {
				t.Fatal(c)
			}
		}
	}
	m := &state.MissionData{World: "GULF2", Conditions: state.MissionConditions{Flags: 768, WindSpeed: 17, Temperature: -4}}
	v := BriefingView{Mission: m, combinedForecast: true, intel: intelVisibility{modern: true, shown: true, category: 256}}
	if v.outlook() != "Sandstorms possible." {
		t.Fatal(v.outlook())
	}
	for _, d := range []r.Visibility{r.UnknownVisibility, r.Limited, r.Good, r.Excellent} {
		if missionClimate(m, 768, d).possible() != "" {
			t.Fatal(d)
		}
	}
	cl := missionClimate(m, 768, r.Poor)
	cl.restrictPreview(r.Limited)
	if cl.possible() != "" {
		t.Fatal("preview retained dust")
	}
	cl = missionClimate(m, 768, r.UnknownVisibility)
	cl.restrictPreview(r.Poor)
	if cl.possible() != "" {
		t.Fatal("forced profile invented descriptor")
	}
	v.forecastClear = true
	if v.outlook() != "" {
		t.Fatal("preflight Clear")
	}
	v.forecastClear = false
	v.intel.draw = 1
	if v.outlook() != "" {
		t.Fatal("Limited")
	}
	v.intel.shown = false
	if v.outlook() != "" {
		t.Fatal("unconfirmed")
	}
	v.intel.draw = 0
	v.intel.shown = true
	v.combinedForecast = false
	if v.outlook() != "" {
		t.Fatal("inactive")
	}
	v.combinedForecast = true
	m.Conditions.WindSpeed = 16
	if v.outlook() != "" {
		t.Fatal("below threshold")
	}
	c := missionClimate(m, 768, r.Poor)
	if c.temperatureC != -20 || c.windKmh != 16*1.852 || !c.night {
		t.Fatal(c)
	}
}

func TestWeatherPublishedTime(t *testing.T) {
	var clock flight.Clock
	var count uint64
	for i := uint64(1); i <= 240000; i++ {
		for _, tick := range clock.Advance(flight.StepDuration()+1, false) {
			if tick.E0 {
				count++
			}
			if missionPhase(i, tick.Phase) != count {
				t.Fatal(i, count, tick)
			}
		}
	}
	m := &state.MissionData{ObjectHash: "repeatable"}
	a := atmosphere.Original()
	a.Mode = "Combined"
	var joined, starts, ends int
	for i := uint64(0); i < 1000; i++ {
		p := i * 384
		b := eventEnvelope(m, p+200)
		if i == 0 {
			if b != 0 {
				t.Fatal("initial")
			}
			continue
		}
		before := eventEnvelope(m, p-1)
		if eventEnvelope(m, p) != before {
			t.Fatal("jump")
		}
		mid := eventEnvelope(m, p+weatherFade/2)
		if b != before {
			if mid != .5 || eventEnvelope(m, p+weatherFade) != b {
				t.Fatal("ease")
			}
			if b == 1 {
				starts++
			} else {
				ends++
			}
		} else if b == 1 {
			joined++
			if mid != 1 {
				t.Fatal("restart")
			}
		}
	}
	if joined < 100 || starts < 150 || ends < 150 {
		t.Fatal(joined, starts, ends)
	}
	t.Log("joined,starts,ends", joined, starts, ends)
	c := climate{region: "ANTC", reduced: true, windKmh: 35, night: true}
	for n := uint16(520); n > 0; n-- {
		e := r.EnvironmentState{PulseRemaining: n, PulseVisible: n%2 == 0}
		if c.layer(m, a, &e, 0).effect != "Blizzard" {
			t.Fatal(n)
		}
	}
	if c.layer(m, a, nil, 0).effect != "" {
		t.Fatal("dry")
	}
	c.reduced = false
	seen := 0
	for n := range 10000 {
		m.Inputs.Seed = int64(n)
		if c.layer(m, a, nil, 0).effect == "Aurora" {
			seen++
		}
	}
	if seen < 2250 || seen > 2750 {
		t.Fatal(seen)
	}
	t.Log("aurora", seen)
	c.region = "PHIL"
	c.reduced = true
	e := r.EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 0x3ffc}
	if c.layer(m, a, &e, 255).effect != "" {
		t.Fatal("before burst")
	}
	e.Step(16)
	if c.layer(m, a, &e, 256).effect != "Storm" {
		t.Fatal("burst")
	}
	c.reduced = false
	if c.layer(m, a, &e, 256).effect != "" {
		t.Fatal("clear")
	}
	c.reduced = true
	for mode, want := range map[string]string{"Original": "", "Enhanced": "Storm", "Combined": "Storm"} {
		a.Mode = mode
		if got := c.layer(m, a, &e, 256).effect; got != want {
			t.Fatal(mode, got)
		}
	}
	a.Mode = "Combined"
	a.Force = "Blizzard"
	c.windKmh = 0
	if c.layer(m, a, nil, 0).effect != "Blizzard" {
		t.Fatal("forced")
	}
	a.Force = "Snow"
	c.region = "EURO"
	if !c.layer(m, a, nil, 0).cool {
		t.Fatal("European snow")
	}
	c.region = "ANTC"
	if c.layer(m, a, nil, 0).cool {
		t.Fatal("polar haze")
	}
}
func TestGraphicsSliderRepeat(t *testing.T) {
	for _, fps := range []int{10, 30, 60, 144} {
		var h sliderRepeat
		now := time.Unix(1, 0)
		count := 0
		for frame := 0; frame <= fps; frame++ {
			var keys []int32
			if frame == 0 {
				keys = []int32{2}
			}
			count += len(h.poll(keys, now.Add(time.Second*time.Duration(frame)/time.Duration(fps)), true, false, true, 1, 2))
		}
		if count != 12 {
			t.Fatal(fps, count)
		}
		for _, stop := range []struct {
			keys         []int32
			active, down bool
		}{{nil, false, true}, {nil, true, false}, {[]int32{3}, true, true}} {
			h.poll([]int32{2}, now, true, false, true, 1, 2)
			h.poll(stop.keys, now, stop.active, false, stop.down, 1, 2)
			if len(h.poll(nil, now.Add(time.Second), true, false, true, 1, 2)) != 0 {
				t.Fatal("held after release or navigation")
			}
		}
	}
}

func TestWeatherNativeFadeAndLightning(t *testing.T) {
	m := &state.MissionData{ObjectHash: "sky"}
	if weatherFade != 122 {
		t.Fatal("fade duration")
	}
	e := r.EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 4}
	// First wet block, then an odd draw. Real indexed rain begins at once.
	for i := 1; i <= 256; i++ {
		e.Step(16)
		if !e.Precipitation() {
			t.Fatal("dry", i)
		}
		w := nativeEnvelope(&e)
		if i == 61 && w != .5 || i == 128 && w != 1 || i == 256 && w > .001 {
			t.Fatal("fade", i, w)
		}
	}
	e.Step(16)
	if e.Precipitation() {
		t.Fatal("expiry")
	}
	e = r.EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 8}
	for range 257 {
		e.Step(16)
	}
	if !e.Precipitation() || nativeEnvelope(&e) != 1 {
		t.Fatal("joined interval")
	}
	last, count := 0, 0
	for i := 0; i < 25600; i++ {
		f := stormLight(m, uint64(i))
		if f != stormLight(m, uint64(i)) || f < 0 || f > .08 {
			t.Fatal("sky", i)
		}
		if f == .078 {
			if last != 0 && (i-last < 155 || i-last > 424) {
				t.Fatal("frequency", last, i)
			}
			count++
			last = i
		}
	}
	if count != 100 {
		t.Fatal(count)
	}
}

// Both artistic renderers consume one mission event. Only the indexed
// composition differs. A sky pulse must not select or restart a shower.
func TestStormContinuity(t *testing.T) {
	m := &state.MissionData{ObjectHash: "continuous"}
	e := r.EnvironmentState{Prefix: "PHIL", Switches: 256, Phase: 255, RNG: 8}
	cl := climate{region: "PHIL", windKmh: 44, reduced: true, visibility: r.Poor}
	w := atmosphere.Original()
	lit := 0
	for ph := uint64(256); ph < 512; ph++ {
		e.Step(16)
		w.Mode = "Combined"
		combined := cl.layer(m, w, &e, ph)
		w.Mode = "Enhanced"
		if enhanced := cl.layer(m, w, &e, ph); enhanced != combined || enhanced.effect != "Storm" {
			t.Fatal(ph, enhanced, combined)
		}
		if stormLight(m, ph) > 0 {
			lit++
		}
		if ph >= 378 && combined.weight != 1 {
			t.Fatal("interrupted native event", ph, combined)
		}
	}
	if lit != 5 {
		t.Fatal(lit)
	}
}
