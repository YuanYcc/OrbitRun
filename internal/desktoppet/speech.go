// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
)

// The native runtime never executes JavaScript or loads dialogue from imported files.
// Only previously shipped, unconditional lines are present; without verified telemetry
// balance, tariff, quota or integration-dependent lines would be misleading.
//
//go:embed speech_catalog.json
var speechCatalog []byte
var catalog struct {
	Digests map[string]string
	Lines   map[string][]string
	Generic []string
}

func init() {
	if err := json.Unmarshal(speechCatalog, &catalog); err != nil {
		panic(err)
	}
}

type Speech struct {
	role     string
	last     string
	taps     []int64
	cooldown int64
	choose   func(int) int
}

func NewSpeech(p Pack) *Speech {
	return &Speech{role: catalog.Digests[hex.EncodeToString(p.fingerprint[:])], choose: rand.IntN}
}

// Tap returns 0 for ignored input, 1 for an accepted greeting and 2 during
// the fourth-tap cooldown. Caller supplies the monotonic time in milliseconds.
func (s *Speech) Tap(now int64) (string, int) {
	if now < s.cooldown {
		return "", 0
	}
	fresh := s.taps[:0]
	for _, t := range s.taps {
		if now-t >= 0 && now-t < 1500 {
			fresh = append(fresh, t)
		}
	}
	s.taps = append(fresh, now)
	if len(s.taps) >= 4 {
		s.cooldown = now + 1000
		s.taps = nil
		return "别摸啦！", 2
	}
	pool := catalog.Generic
	if own := catalog.Lines[s.role]; len(own) > 0 && s.choose(100) < 18 {
		pool = own
	}
	at := s.choose(len(pool))
	if len(pool) > 1 && pool[at] == s.last {
		at = (at + 1 + s.choose(len(pool)-1)) % len(pool)
	}
	s.last = pool[at]
	return s.last, 1
}
