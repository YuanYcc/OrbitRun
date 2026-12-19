// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"image"
	"image/color"
	"math"
)

// desktopPetArtFrame is a deliberately restrained two-beat walk rig. It moves the
// upper body as a unit, keeping the face unwarped. The inverse transform is
// eased into each lower leg, so a stroke stays attached to her costume.
func desktopPetArtFrame(art *image.RGBA, frame int) *image.RGBA {
	if frame&7 == 0 {
		return art
	}
	b := art.Bounds()
	w, h := b.Dx(), b.Dy()
	result := image.NewRGBA(b)
	stride := [8]float64{0, .72, 1, .72, 0, -.72, -1, -.72}[frame&7]
	raise := [8]float64{0, 1, 1, .28, 0, 1, 1, .28}[frame&7]
	bodyLift := float64(h) * .008 * raise
	for y := 0; y < h; y++ {
		leg := math.Max(0, math.Min(1, (float64(y)/float64(h)-.73)/.24))
		leg = leg * leg * (3 - 2*leg)
		for x := 0; x < w; x++ {
			// The neutral band prevents a discontinuity where the two proxy legs meet.
			side := math.Max(-1, math.Min(1, (float64(x)/float64(w)-.5)*10))
			footLift := math.Max(0, side*stride) * leg * float64(h) * .020
			xx := float64(x) - side*stride*leg*float64(w)*.015
			yy := float64(y) + bodyLift + footLift
			result.SetRGBA(x+b.Min.X, y+b.Min.Y, petArtBilinear(art, xx, yy))
		}
	}
	return result
}

func petArtBilinear(src *image.RGBA, x, y float64) color.RGBA {
	xx, yy := int(math.Floor(x)), int(math.Floor(y))
	dx, dy := x-float64(xx), y-float64(yy)
	b := src.Bounds()
	p := [4]color.RGBA{src.RGBAAt(xx+b.Min.X, yy+b.Min.Y), src.RGBAAt(xx+1+b.Min.X, yy+b.Min.Y), src.RGBAAt(xx+b.Min.X, yy+1+b.Min.Y), src.RGBAAt(xx+1+b.Min.X, yy+1+b.Min.Y)}
	weights := [4]float64{(1 - dx) * (1 - dy), dx * (1 - dy), (1 - dx) * dy, dx * dy}
	var r, g, blue, a float64
	for i, k := range weights {
		r += float64(p[i].R) * k
		g += float64(p[i].G) * k
		blue += float64(p[i].B) * k
		a += float64(p[i].A) * k
	}
	return color.RGBA{R: uint8(r + .5), G: uint8(g + .5), B: uint8(blue + .5), A: uint8(a + .5)}
}
