package menus

import (
	"fmt"
	"gunship2000-assets/internal/distance"
	"testing"
)

func TestFlightRangeLabels(t *testing.T) {
	for _, objects := range []bool{false, true} {
		if flightRange(0, objects) != "Original" || flightRange(distance.Extreme+1, objects) != "Entire Map" {
			t.Fatal("special choices")
		}
		for level := 1; level <= distance.Extreme; level++ {
			ring := level + 2
			if objects {
				ring--
			}
			want := fmt.Sprintf("%.1f km", float64(ring*8192)/8000)
			if label := flightRange(level, objects); label != want {
				t.Fatalf("level %d objects %v got %s want %s", level, objects, label, want)
			}
		}
	}
}
