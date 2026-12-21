// Package distance defines display preferences shared by SETUP and the game.
// The zero value keeps the adaptive walk with conservative visibility enabled.
package distance

import "fmt"

const Extreme = 8

type Settings struct {
	Terrain              int  `json:"terrain"`
	Objects              int  `json:"objects"`
	DisableObjectLOD     bool `json:"disable_object_lod"`
	DisableVegetationLOD bool `json:"disable_vegetation_lod"`
	DisableImproved      bool `json:"disable_improved_visibility"`
}

func (s Settings) Normalized() Settings {
	if s.Terrain < 0 || s.Terrain > Extreme {
		s.Terrain = 0
	}
	s.Objects = max(0, min(s.Terrain, s.Objects))
	return s
}

func (s Settings) Active() bool {
	return s.Terrain > 0 || !s.DisableImproved || !s.DisableObjectLOD || !s.DisableVegetationLOD
}

func Labels(objects bool) []string {
	names := make([]string, Extreme+1)
	names[0] = "Original"
	for level := 1; level < len(names); level++ {
		width := level*2 + 5
		if objects {
			width -= 2
		}
		names[level] = fmt.Sprintf("%dx%d", width, width)
	}
	return names
}

func (s *Settings) Adjust(objects bool, delta int) {
	*s = s.Normalized()
	if objects {
		s.Objects = min(s.Terrain, max(0, s.Objects+delta))
	} else {
		s.Terrain = min(Extreme, max(0, s.Terrain+delta))
		*s = s.Normalized()
	}
}
