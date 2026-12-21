package menus

import (
	"testing"
	"time"
)

func TestGPSArrowRate(t *testing.T) {
	for _, fps := range []int{15, 30, 60, 144} {
		var a gpsArrow
		sum := 0
		for i := 0; i <= fps; i++ {
			now := time.Second * time.Duration(i) / time.Duration(fps)
			sum += a.step(now, false, true, 10)
			if now < 200*time.Millisecond && sum != 1 {
				t.Fatal("tap", sum)
			}
		}
		if sum != 26 || a.step(time.Second, true, false, 10) != -1 || a.step(time.Second, false, false, 10) != 0 || a.step(time.Second, true, false, 10) != -1 {
			t.Fatal(fps, sum)
		}
	}
}
