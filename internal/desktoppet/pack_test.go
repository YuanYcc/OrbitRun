// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"testing"
)

func TestNativeReadsLegacyAndExtendedPacks(t *testing.T) {
	legacy, err := os.ReadFile("../../tests/fixtures/pets/Orbit-Bot.opet")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(legacy)
	if err != nil || p.Pose != nil || p.WalkFrames != p.Frames {
		t.Fatalf("legacy: %v", err)
	}
	var src bytes.Buffer
	if err = png.Encode(&src, image.NewNRGBA(image.Rect(0, 0, 96, 40))); err != nil {
		t.Fatal(err)
	}
	hdr := []byte("{\"name\":\"Pose\",\"width\":24,\"height\":40,\"columns\":4,\"frames\":4,\"walkFrames\":2,\"period\":900,\"step\":12,\"pose\":{\"seat\":null,\"gestureStart\":2,\"gestureCount\":2}}")
	data := append([]byte("OPET1\n"), binary.LittleEndian.AppendUint32(nil, uint32(len(hdr)))...)
	data = append(data, hdr...)
	data = append(data, src.Bytes()...)
	p, err = Parse(data)
	if err != nil || p.WalkFrames != 2 || p.Pose == nil || p.Pose.GestureStart != 2 || p.Pose.GestureCount != 2 {
		t.Fatalf("extended: %v", err)
	}
	if _, err = Parse(append(data, 0)); err == nil {
		t.Fatal("accepted a trailing byte")
	}
	for i := 0; i < len(data); i += 19 {
		if _, err = Parse(data[:i]); err == nil {
			t.Fatalf("accepted truncation to %d", i)
		}
	}
}
