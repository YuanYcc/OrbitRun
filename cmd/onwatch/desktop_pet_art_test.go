// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestDesktopPetArtKeepsShapeAndPremultiply(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 160))
	draw.Draw(src, image.Rect(21, 40, 80, 148), &image.Uniform{C: color.RGBA{120, 40, 10, 200}}, image.Point{}, draw.Src)
	for frame := 0; frame < 8; frame++ {
		f := desktopPetArtFrame(src, frame)
		if f.Bounds() != src.Bounds() {
			t.Fatal("walk changed logical bounds")
		}
		if c := f.RGBAAt(50, 90); c != (color.RGBA{120, 40, 10, 200}) {
			t.Fatalf("upper body changed: %v", c)
		}
		for i := 0; i < len(f.Pix); i += 4 {
			p := f.Pix[i : i+4]
			if p[0] > p[3] || p[1] > p[3] || p[2] > p[3] {
				t.Fatal("invalid alpha near edge")
			}
		}
	}
	if desktopPetArtFrame(src, 2).RGBAAt(80, 146) == src.RGBAAt(80, 146) &&
		desktopPetArtFrame(src, 2).RGBAAt(21, 146) == src.RGBAAt(21, 146) {
		t.Fatal("lower-body pose has no movement")
	}
}
