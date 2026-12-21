//go:build !headless

package menus

import (
	"testing"
	"time"
)

func TestGL2aEngineCounters(t *testing.T) {
	info := "drm-client-id: 12\ndrm-pdev: 0000:03:00.0\ndrm-engine-capacity-render: 2\ndrm-engine-render: 500000000 ns\n"
	after := map[string]engine{}
	parseEngines(info, "0000:03:01.0", after)
	if len(after) != 0 {
		t.Fatal("other adapter")
	}
	for range 2 {
		parseEngines(info, "0000:03:00.0", after)
	}
	if len(after) != 1 || engineDelta(nil, after, time.Second).valid {
		t.Fatal("ambiguous sample", after)
	}
	before := map[string]engine{"render:12": {capacity: 2}}
	u := engineDelta(before, after, time.Second)
	if !u.valid || u.whole || u.percent != 25 || engineDelta(after, before, time.Second).valid {
		t.Fatal(u)
	}
}
