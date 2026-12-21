package cockpit

import (
	"gunship2000-assets/internal/distance"
	"testing"
)

func TestGraphicsPanelDestination(t *testing.T) {
	a := new(Assets)
	a.ScenePresentation.ConfirmationRemap = make([]byte, 256)
	d := Layer(make([]byte, draftSize))
	_ = a.DrawGraphicsMenu(d, nil, nil, 0, 1, distance.Settings{})
	i := 41*320 + 23
	if d[i+logicalPixels] != untouched|32 || d[i+logicalPixels-1] != untouched {
		t.Fatal("missing destination or changed outside panel")
	}
	PutLogical(d, i, 0)
	if d[i+logicalPixels] != 0 {
		t.Fatal("black must cover")
	}
}
