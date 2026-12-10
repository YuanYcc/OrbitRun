// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"encoding/hex"
	"slices"
	"testing"
)

func TestRuntimeSpeechComesFromVerifiedBytesNeverManifestName(t *testing.T) {
	if len(catalog.Digests) != 48 || len(catalog.Lines) != 8 || len(catalog.Generic) == 0 {
		t.Fatal("missing catalog")
	}
	for hash, role := range catalog.Digests {
		p := Pack{Name: "not an identity"}
		sum, e := hex.DecodeString(hash)
		if e != nil {
			t.Fatal(e)
		}
		copy(p.fingerprint[:], sum)
		s := NewSpeech(p)
		s.choose = func(int) int { return 0 }
		line, k := s.Tap(2000)
		if s.role != role || k != 1 || line == "" || !slices.Contains(catalog.Lines[role], line) {
			t.Fatalf("%s", role)
		}
	}
	for i := 0; i < 200; i++ {
		s := NewSpeech(Pack{Name: "DeepSeek · Q 版"})
		s.choose = func(n int) int { return i % n }
		line, k := s.Tap(2000)
		if s.role != "" || k != 1 || !slices.Contains(catalog.Generic, line) {
			t.Fatal("unverified pack escaped generic pool")
		}
	}
}
func TestFourthTapCooldownDoesNotFreezeOrReplay(t *testing.T) {
	s := NewSpeech(Pack{})
	s.choose = func(int) int { return 0 }
	l1, _ := s.Tap(1000)
	l2, _ := s.Tap(1100)
	if l1 == l2 {
		t.Fatal("repeated line")
	}
	if _, k := s.Tap(1200); k != 1 {
		t.Fatal(k)
	}
	if l, k := s.Tap(1300); k != 2 || l != "别摸啦！" {
		t.Fatal(l, k)
	}
	if l, k := s.Tap(2299); k != 0 || l != "" {
		t.Fatal(l, k)
	}
	if _, k := s.Tap(2300); k != 1 {
		t.Fatal(k)
	}
	for _, ms := range []int64{3900, 4000, 4800} {
		if _, k := s.Tap(ms); k != 1 {
			t.Fatal(k)
		}
	}
}
