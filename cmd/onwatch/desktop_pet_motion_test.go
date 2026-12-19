// SPDX-License-Identifier: AGPL-3.0-only

package main

import "testing"

func TestDesktopPetMovementStaysInMonitorWorkArea(t *testing.T) {
	work := desktopPetBounds{-1920, -120, 0, 920}
	p, direction := walkDesktopPet(desktopPetPoint{-111, 887}, work, 110, 116, 1, 3)
	if p != (desktopPetPoint{-110, 804}) || direction != -1 {
		t.Fatalf("right boundary: (%+v, %d)", p, direction)
	}
	p, direction = walkDesktopPet(desktopPetPoint{-1919, -120}, work, 110, 116, -1, 3)
	if p != (desktopPetPoint{-1920, -120}) || direction != 1 {
		t.Fatalf("left boundary: (%+v, %d)", p, direction)
	}
	p, direction = walkDesktopPet(p, work, 110, 116, direction, 3)
	if p != (desktopPetPoint{-1917, -120}) || direction != 1 {
		t.Fatalf("return from boundary: (%+v, %d)", p, direction)
	}
}

func TestDesktopPetClampsDraggedPosition(t *testing.T) {
	work := desktopPetBounds{-640, 100, -10, 650}
	p := clampDesktopPet(desktopPetPoint{80, -10}, work, 110, 116)
	if p != (desktopPetPoint{-120, 100}) {
		t.Fatalf("drag clamp: %+v", p)
	}
	work = desktopPetBounds{20, 20, 30, 40}
	p, direction := walkDesktopPet(desktopPetPoint{80, -10}, work, 110, 116, 1, 3)
	if p != (desktopPetPoint{20, 20}) || direction != 1 {
		t.Fatalf("tiny monitor: (%+v, %d)", p, direction)
	}
}

func TestDesktopPetSizesScaleWithMonitorWorkArea(t *testing.T) {
	work := desktopPetBounds{-1280, -20, 0, 980}
	for i, expected := range []int32{200, 250, 333, 500} {
		got := desktopPetDimensions(work, 3, 5, i)
		if got.Y != expected || got.X != (expected*3+2)/5 {
			t.Fatalf("size %d: dimensions %+v want height %d preserving 3:5", i, got, expected)
		}
	}
	got := desktopPetDimensions(desktopPetBounds{0, 0, 60, 300}, 2, 1, 3)
	if got != (desktopPetPoint{60, 30}) {
		t.Fatalf("wide sprite fits narrow monitor: %+v", got)
	}
	if got := desktopPetDimensions(work, 110, 116, 4); got != (desktopPetPoint{}) {
		t.Fatalf("unknown size: %+v", got)
	}
}
