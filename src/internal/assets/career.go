package assets

import "embed"

//go:embed *.png
var careerArtwork embed.FS

const RetirementRankImage = "pentagon.png"
const RetirementServiceImage = "fort-rucker.png"

// ReadCareerArtwork reads a bundled screen without involving the prepared packs.
func ReadCareerArtwork(name string) ([]byte, error) {
	return careerArtwork.ReadFile(name)
}
 