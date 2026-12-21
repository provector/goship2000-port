//go:build devtools

package menus

import (
	"gunship2000-assets/game/assets"
	"os"
	"strings"
	"testing"
)

func TestInspectionRoutes(t *testing.T) {
	root := os.Getenv("GS2000_TEST_MISSIONS")
	if root == "" {
		t.Skip("requires prepared mission data")
	}
	data, err := assets.LoadFrontEndAssets(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"gl2-armorer", "gl2-coast-EURO7", "gl2-coast-GULF5"} {
		c := missionController(t)
		c.Office.Assets = data
		c.Menus = data.Menus
		c.simulationProfile = ""
		c.ConfigurePreflightGPS(false, t.TempDir())
		if _, err := c.ConfigureTestScenario(id); err != nil {
			t.Fatal(id, err)
		}
		if id == "gl2-armorer" {
			v := c.Mission.View
			v.SetPaper(1)
			s := v.IntelligenceText()
			if !strings.Contains(s, "HELLFIRE") || !strings.Contains(s, "TOW-2") {
				t.Fatal(s)
			}
		}
	}
}
