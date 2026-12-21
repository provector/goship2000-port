package menus

import (
	"bytes"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/state"
	"image"
	"strings"
	"testing"
)

func TestArmorerPaper(t *testing.T) {
	// Unequal IDs and ordinals, no external assets, no enemy aircraft.
	m := &state.MissionData{}
	a := &assets.MissionAssets{Generation: &assets.MissionGenerationData{}, Preflight: &assets.PreflightAssets{SystemOrder: []int{8, 4, 2}}, AircraftDefinitions: map[int][]byte{}, WeaponDefinitions: map[int][]byte{}}
	for id, name := range []string{"DEFENDER", "KIOWA", "APACHE"} {
		a.AircraftDefinitions[id] = append(make([]byte, 38), name...)
	}
	for i, name := range []string{"TOW-2", "HELLFIRE", "SIDEARM"} {
		a.WeaponDefinitions[a.Preflight.SystemOrder[i]] = append(make([]byte, 26), name...)
	}
	v := &BriefingView{Mission: m, Assets: a}
	before := v.IntelligenceText()
	if strings.Contains(before, "armorer") {
		t.Fatal(before)
	}
	m.CampaignUnavailableAircraft = []int{0, 1, -1, -1}
	if v.IntelligenceText() != before {
		t.Fatal("A22956 gates on weapon count")
	}
	m.CampaignUnavailableSystems = []int{0, 1, 2, -1}
	want := "The armorer reports that additional %cDEFENDER%c and %cKIOWA%c helicopters and %cTOW-2%c, %cHELLFIRE%c and %cSIDEARM%c weapon systems are currently not available."
	if !strings.HasSuffix(v.IntelligenceText(), want) {
		t.Error(v.IntelligenceText())
	}
	mask := image.NewPaletted(image.Rect(0, 0, 96, 1), nil)
	metrics := assets.FontMetrics{SchemaVersion: 1, First: 32, Last: 127, Height: 1, AtlasSize: [2]int{96, 1}}
	for i := range mask.Pix {
		if i > 0 {
			mask.Pix[i] = 1
		}
		metrics.Glyphs = append(metrics.Glyphs, assets.FontGlyph{Byte: i + 32, Width: 1, Advance: 1, Rect: [4]int{i, 0, 1, 1}})
	}
	metrics.AtlasMaskSHA256 = assets.Hash(mask.Pix)
	font, err := assets.NewBitmapFont(metrics, mask)
	if err != nil {
		t.Fatal(err)
	}
	a.Fonts = map[int]*assets.BitmapFont{2: font}
	frame := v.PaperFrame(1)
	if n := bytes.Count(frame[24*320:191*320], []byte{4}); n != len("DEFENDERKIOWATOW-2HELLFIRESIDEARM") {
		t.Errorf("highlighted name pixels %d", n)
	}
	m.CampaignUnavailableAircraft = nil
	m.CampaignUnavailableSystems = []int{1}
	m.Inputs.Campaign = &state.CampaignGenerationInputs{LossWord: 2}
	if !strings.HasSuffix(v.IntelligenceText(), "due to unexpected heavy losses, additional %cHELLFIRE%c weapon system is currently not available.") {
		t.Error(v.IntelligenceText())
	}
}
func TestStationaryUnderlyingPaper(t *testing.T) {
	tr := paperTransition{Motion: paperNext, From: make([]byte, 64000), To: make([]byte, 64000)}
	for i := range tr.From {
		tr.From[i] = byte(i % 239)
		tr.To[i] = byte((i*3 + 13) % 251)
	}
	for _, p := range []int{12, 72, 144, 216, 227} {
		tr.Offset = p
		f := tr.frame()
		for i, got := range f {
			want := tr.From[i]
			x := i % 320
			if x < paperPanelWidth && i/320 < paperViewHeight {
				want = tr.To[i]
				if x+p < paperPanelWidth {
					want = tr.From[i+p]
				}
			}
			if got != want {
				t.Errorf("offset %d pixel %d got %d want %d", p, i, got, want)
				break
			}
		}
	}
}
