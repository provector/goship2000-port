//go:build !headless || gl1

package glterrain

import (
	"gunship2000-assets/game/assets"
	"os"
	"testing"
)

func TestPatternReplica(t *testing.T) {
	root := os.Getenv("GS2000_TEST_MISSIONS")
	if root == "" {
		t.Skip("prepared assets")
	}
	b, e := assets.LoadWorldAssets(root)
	if e != nil {
		t.Fatal(e)
	}
	f := b.TerrainFeedback
	atlas := patternAtlas(f)
	for y := 0; y < 200; y += 13 {
		for l := range 320 {
			for _, length := range []int{1, 2, 7, 8, 47, 319} {
				r := min(l+length-1, 319)
				u := l + (r-l+1)%2
				for seed := range byte(4) {
					a, h := seed, seed^3
					pre := func(k int) byte {
						if k < u%2 {
							return 0
						}
						return atlas[64000+y*320+k][u%2]
					}
					d0, d1 := pre(u-2)^a, pre(u-1)^h
					for x := u; x <= r; x += 2 {
						a, h = a^h^(f.Low2(y*320+x)&3), a
						v := [3]byte{d0 ^ d1, d1, d0}
						i := ((x - u) / 2) % 3
						if a != pre(x)^v[i] || h != pre(x+1)^v[(i+2)%3] {
							t.Fatal(y, l, r, x, seed)
						}
					}
				}
			}
		}
	}
	var mesh Terrain
	ship := b.Geometries[b.Models[64]]
	mesh.compile(ship, map[uint16]bool{})
	white := 0
	for _, v := range mesh.Vertices {
		if int(v.Word)&65535 == 0xf0f {
			if int(v.Word)&sharedDepth == 0 || v.XYZ[1] != 360 {
				t.Fatal("lost deck plane", v)
			}
			white++
		}
	}
	if white != 16 {
		t.Fatal(white)
	}
}
func TestWindPatternClock(t *testing.T) {
	var a, b Batch
	a.Wind(2, 12, 0, 0)
	b.Wind(2, 12, 0, 0)
	if a != b || a.values[38] != 0 || a.values[39] != -1 {
		t.Fatal(a)
	}
	a.Wind(1, 0, 0, 0)
	b.Wind(1, 123, 0, 16384)
	if a != b || a.values[39] != -1 {
		t.Fatal("calm wind advanced")
	}
	for speed := 1; speed <= 30; speed++ {
		step := 12 - speed/3
		for i := range 6 {
			a.Wind(1, uint64(i*step), speed, 0)
			b.Wind(1, uint64((i+6)*step), speed, 16384)
			if a != b || a.values[39] != float32(i) {
				t.Fatal(speed, i, a)
			}
		}
	}
	a.Wind(1, 21, 30, 16384)
	b.Wind(1, 21, 30, 16384)
	if a != b || a.values[38] != 1 || a.values[39] != 4.5 {
		t.Fatal(a)
	}
}
