// SPDX-License-Identifier: AGPL-3.0-only

package main

type desktopPetPoint struct{ X, Y int32 }
type desktopPetBounds struct{ Left, Top, Right, Bottom int32 }

func petClamp(value, lo, hi int32) int32 {
	if hi < lo || value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}

func clampDesktopPet(p desktopPetPoint, work desktopPetBounds, width, height int32) desktopPetPoint {
	return desktopPetPoint{
		petClamp(p.X, work.Left, work.Right-width),
		petClamp(p.Y, work.Top, work.Bottom-height),
	}
}

func walkDesktopPet(p desktopPetPoint, work desktopPetBounds, width, height, direction, speed int32) (desktopPetPoint, int32) {
	p = clampDesktopPet(p, work, width, height)
	left, right := work.Left, work.Right-width
	if right <= left {
		return p, direction
	}
	candidate := p.X + direction*speed
	if candidate <= left {
		return desktopPetPoint{left, p.Y}, 1
	}
	if candidate >= right {
		return desktopPetPoint{right, p.Y}, -1
	}
	return desktopPetPoint{candidate, p.Y}, direction
}

// Work-area ratios apply to total sprite height, not screen height. The fit
// preserves the art's aspect ratio and stays clear of taskbars and docks.
var desktopPetSizeDivisors = [...]int32{5, 4, 3, 2}

func desktopPetDimensions(work desktopPetBounds, sourceWidth, sourceHeight int32, size int) desktopPetPoint {
	maxWidth, maxHeight := work.Right-work.Left, work.Bottom-work.Top
	if maxWidth < 1 || maxHeight < 1 || sourceWidth < 1 || sourceHeight < 1 || size < 0 || size >= len(desktopPetSizeDivisors) {
		return desktopPetPoint{}
	}
	h := max(int32(1), maxHeight/desktopPetSizeDivisors[size])
	w := max(int32(1), int32((int64(h)*int64(sourceWidth)+int64(sourceHeight)/2)/int64(sourceHeight)))
	if w > maxWidth {
		w = maxWidth
		h = max(int32(1), int32(int64(w)*int64(sourceHeight)/int64(sourceWidth)))
	}
	return desktopPetPoint{w, min(h, maxHeight)}
}
