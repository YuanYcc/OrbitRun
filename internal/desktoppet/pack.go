// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"os"
)

const MaxPack = 6 * 1024 * 1024

type Pose struct {
	Seat         *int
	GestureStart int
	GestureCount int
}
type Pack struct {
	fingerprint                                              [32]byte // derived from exact packaged bytes, never loaded from its manifest
	Name                                                     string
	Width, Height, Columns, Frames, WalkFrames, Period, Step int
	Pose                                                     *Pose
	PNG                                                      []byte
}

func Read(path string) (Pack, error) {
	f, err := os.Open(path)
	if err != nil {
		return Pack{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return Pack{}, errors.New("pet pack must be a regular file")
	}
	if stat.Size() > MaxPack {
		return Pack{}, errors.New("pet pack exceeds 6 MiB")
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxPack+1))
	if err != nil {
		return Pack{}, err
	}
	return Parse(b)
}

func Parse(b []byte) (Pack, error) {
	var p Pack
	bad := errors.New("invalid OrbitRun .opet pack")
	if len(b) < 43 || len(b) > MaxPack || !bytes.Equal(b[:6], []byte("OPET1\n")) {
		return p, bad
	}
	n := int(binary.LittleEndian.Uint32(b[6:10]))
	if n < 20 || n > 1024 || 10+n+33 > len(b) {
		return p, bad
	}
	if json.Unmarshal(b[10:10+n], &p) != nil {
		return Pack{}, bad
	}
	rangeOK := func(v, a, z int) bool { return a <= v && v <= z }
	if p.Name == "" || len([]rune(p.Name)) > 56 || !rangeOK(p.Width, 24, 512) || !rangeOK(p.Height, 32, 512) ||
		!rangeOK(p.Columns, 1, 12) || !rangeOK(p.Frames, 2, 96) || p.Columns > p.Frames ||
		!rangeOK(p.Period, 450, 6000) || !rangeOK(p.Step, 0, p.Width) {
		return Pack{}, bad
	}
	if p.WalkFrames == 0 {
		p.WalkFrames = p.Frames
	}
	if !rangeOK(p.WalkFrames, 2, p.Frames) {
		return Pack{}, bad
	}
	if p.Pose != nil {
		q := p.Pose
		if !rangeOK(q.GestureStart, p.WalkFrames, p.Frames-1) || !rangeOK(q.GestureCount, 2, p.Frames-q.GestureStart) {
			return Pack{}, bad
		}
		if q.Seat != nil && (!rangeOK(*q.Seat, p.WalkFrames, p.Frames-1) || *q.Seat >= q.GestureStart && *q.Seat < q.GestureStart+q.GestureCount) {
			return Pack{}, bad
		}
	}
	p.PNG = b[10+n:]
	w, h := p.Width*p.Columns, p.Height*((p.Frames+p.Columns-1)/p.Columns)
	if w > 4096 || h > 4096 || w*h > 5*1024*1024 {
		return Pack{}, bad
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(p.PNG))
	if err != nil || cfg.Width != w || cfg.Height != h {
		return Pack{}, bad
	}
	// Only static RGBA PNG, not APNG or embedded metadata.
	if p.PNG[24] != 8 || p.PNG[25] != 6 || p.PNG[28] != 0 {
		return Pack{}, bad
	}
	pos := 8
	haveData := false
	for pos+12 <= len(p.PNG) {
		l := int(binary.BigEndian.Uint32(p.PNG[pos:]))
		if l > len(p.PNG)-pos-12 {
			return Pack{}, bad
		}
		tag := string(p.PNG[pos+4 : pos+8])
		first := pos == 8
		pos += 12 + l
		switch tag {
		case "IHDR":
			if !first || l != 13 {
				return Pack{}, bad
			}
		case "IDAT":
			if first {
				return Pack{}, bad
			}
			haveData = true
		case "IEND":
			if l != 0 || !haveData || pos != len(p.PNG) {
				return Pack{}, bad
			}
			p.fingerprint = sha256.Sum256(b)
			return p, nil
		default:
			return Pack{}, bad
		}
	}
	return Pack{}, bad
}
