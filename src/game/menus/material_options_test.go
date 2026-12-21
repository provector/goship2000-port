package menus

import (
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestPatternDraftIsolation(t *testing.T) {
	g := graphicsOptions{row: 1}
	g.move(1)
	if g.row != 2 {
		t.Fatal(g.row)
	}
	g.page = debugRoot
	g.row = 0
	g.cycle(1)
	if g.gpu.PatternMotion != "" {
		t.Fatal("software draft changed")
	}
	g.gpu.OpenGL = true
	before := g.draft
	for i, m := range configuration.PatternModes() {
		if g.gpu.PatternIndex() != 1-i {
			t.Fatal(m)
		}
		g.cycle(1)
	}
	if g.draft != before || g.gpu.PatternIndex() != 1 {
		t.Fatal("non-material preference changed")
	}
	g.move(1)
	if g.row != 1 {
		t.Fatal("navigation")
	}
}
