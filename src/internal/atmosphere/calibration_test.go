package atmosphere

import "testing"

func TestWeatherGainCalibration(t *testing.T) {
	w := Original()
	for j, v := range []int{w.Intensity, w.Density, w.Wind, w.Speed} {
		want := [4]int{100, 100, 80, 80}[j]
		if WeatherGain(j, 25) != want || WeatherGain(j, 50) != want*2 || v != 2*want {
			t.Fatal(j, v)
		}
		for i := range 101 {
			gain := WeatherGain(j, i)
			if WeatherPercent(j, gain) != float64(i) || validGain(gain, j, -1) != gain {
				t.Fatal(j, i, gain)
			}
		}
	}
	old := Weather{Mode: "Combined", Intensity: 65, Density: 60, Wind: 65, Speed: 50, Force: "Automatic"}
	if old.Normalized() != old {
		t.Fatal("prior physical gains changed")
	}
}
func TestAtmosphereDistanceAdjustment(t *testing.T) {
	for _, p := range Trials() {
		if nativeDistance(p.Level(0)) != p.Start || nativeDistance(p.Level(1)) != p.Full {
			t.Fatal(p)
		}
		for i := range 100 {
			p.SetLevel(0, i)
			if p.Level(0) != i || p.Start >= p.Full {
				t.Fatal(i, p)
			}
		}
		for i := 100; i >= 0; i-- {
			p.SetLevel(1, i)
			if p.Level(1) != i || p.Start > p.Full || i > 0 && p.Start == p.Full {
				t.Fatal(i, p)
			}
		}
	}
}
