// SPDX-License-Identifier: AGPL-3.0-only
package dshingress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Scope, []Frame) {
	t.Helper()
	b, e := os.ReadFile("testdata/strict-one.jsonl")
	if e != nil {
		t.Fatal(e)
	}
	var frames []Frame
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte{'\n'}) {
		var f struct {
			Outbound bool
			Frame    json.RawMessage
		}
		if json.Unmarshal(line, &f) != nil {
			t.Fatal("bad synthetic fixture")
		}
		frames = append(frames, Frame{f.Outbound, f.Frame})
	}
	return Scope{"synthetic-owned-session", "298c6844f1044d65881e0cbf3f0643d5", "private-local", "fixture-4b", digest("Synthetic: preserve middle edit."), digest("synthetic exact pre-send enrollment")}, frames
}
func get(s Scope, fs []Frame) (Evidence, error) {
	return Read(context.Background(), s, func(ctx context.Context, y func(Frame) error) error {
		for _, f := range fs {
			if e := y(f); e != nil {
				return e
			}
		}
		return nil
	})
}
func TestDSHOriginalNativeReceiveProjection(t *testing.T) {
	s, frames := fixture(t)
	ev, e := get(s, frames)
	f, ok := ev.Facts()
	if e != nil || !ok || f.MessageSHA != digest(s.ClientID) || f.SessionSHA != digest(s.Session) || f.NativeMessageSHA != digest("5da5c5cd-e93a-4438-96f2-b77cd9cf3a0e") || f.InputSHA != s.InputSHA || f.AdmissionSHA != s.AdmissionSHA || f.Provider != s.Provider || f.Model != s.Model || f.TurnSHA != digest("orbitrun:dsh-native-turn:v1\x00"+s.Session+"\x001") || len(f.CompleteIngressSHA) != 64 {
		t.Fatal(f, e)
	}
	ev2, e := get(s, frames)
	f2, _ := ev2.Facts()
	if e != nil || f != f2 {
		t.Fatal("read not stable")
	}
	// Same approved bytes in another root/request or a different model/turn are not the same evidence.
	type edit func([]Frame) []Frame
	remove := func(i int) edit { return func(a []Frame) []Frame { return slices.Delete(a, i, i+1) } }
	twice := func(i int) edit { return func(a []Frame) []Frame { return slices.Insert(a, i, a[i]) } }
	change := func(i int, x, y string) edit {
		return func(a []Frame) []Frame {
			if !bytes.Contains(a[i].Bytes, []byte(x)) {
				t.Fatal("bad mutation", i, x)
			}
			a[i].Bytes = bytes.ReplaceAll(a[i].Bytes, []byte(x), []byte(y))
			return a
		}
	}
	for _, tc := range []struct {
		n  string
		op edit
	}{
		{"second-send", twice(0)}, {"missing-original-ack", remove(2)}, {"second-ack", twice(2)}, {"enqueue-only", func(a []Frame) []Frame { return a[:3] }}, {"lost-queue-entry", remove(1)}, {"changed-native-id", change(2, "5da5c5cd", "6da5c5cd")}, {"extra-admission", twice(7)}, {"other-model", change(8, "fixture-4b", "fixture-8b")}, {"wrong-route", change(8, "private-local", "remote-cloud")}, {"disconnected", remove(14)}, {"idle-only", remove(10)}, {"wrong-session", change(1, s.Session, "other-session")}, {"wrong-sender", change(0, s.ClientID, "398c6844f1044d65881e0cbf3f0643d5")}, {"different-bytes", change(0, "middle", "final")}, {"different-received-bytes", change(7, "middle", "final")}, {"foreign-user-source", change(7, `"kind":"user"`, `"kind":"plugin"`)}, {"gapped-seq", change(4, `"seq":1`, `"seq":7`)}, {"different-turn", change(10, `"turn":1`, `"turn":2`)}, {"bad-state", change(10, "completed", "interrupted")}, {"undo-unknown", change(9, "step/end", "compaction/end")}, {"no-rpc-replay", change(3, "session/wait", "session/resume")}, {"foreign-event", change(8, s.Session, "hidden-other-session")}, {"input-duplicate-key", change(0, `"text":`, `"text":"x","text":`)}, {"direction-mix", func(a []Frame) []Frame { a[2].Outbound = true; return a }}, {"extra-after-seal", func(a []Frame) []Frame { return append(a, a[0]) }}, {"unexpected-platform-extension", change(1, `"target":"next-turn"`, `"outcome":"canceled","target":"next-turn"`)}, {"false-empty-response", change(12, `"result":{}`, `"result":null`)},
	} {
		t.Run(tc.n, func(t *testing.T) {
			f, e := get(s, tc.op(slices.Clone(frames)))
			if _, ok := f.Facts(); e == nil || ok {
				t.Fatal("false positive")
			}
		})
	}
	// Duplicating a native admission with well-formed increasing event numbers must
	// fail in its own right, not only because a replay happens to repeat a seq.
	for _, at := range []int{1, 7} {
		more := slices.Insert(slices.Clone(frames), at, frames[at])
		n := 0
		for j, f := range more {
			var w map[string]any
			if json.Unmarshal(f.Bytes, &w) != nil {
				t.Fatal("fixture")
			}
			if w["method"] == "session.event" {
				w["params"].(map[string]any)["event"].(map[string]any)["seq"] = n
				n++
				more[j].Bytes, _ = json.Marshal(w)
			}
		}
		if _, e := get(s, more); e == nil {
			t.Fatal("duplicate acceptance with contiguous native seq", at)
		}
	}
	scoped := s
	scoped.Model = "default"
	if _, e := get(scoped, frames); e == nil {
		t.Fatal("implicit model accepted")
	}
	wrongId := s
	wrongId.ClientID = strings.Repeat("0", 32)
	if _, e := get(wrongId, frames); e == nil {
		t.Fatal("zero client id accepted")
	}
	// A buggy upstream enumerator must not suppress an invalid frame callback or EOF.
	broken := func(_ context.Context, y func(Frame) error) error {
		for _, v := range frames {
			_ = y(v)
		}
		_ = y(frames[0])
		return nil
	}
	if _, e := Read(context.Background(), s, broken); e == nil {
		t.Fatal("ignored bad tail")
	}
	if _, e := Read(context.Background(), s, func(_ context.Context, y func(Frame) error) error {
		for _, v := range frames {
			if e := y(v); e != nil {
				return e
			}
		}
		return errors.New("uncertain producer teardown")
	}); e == nil {
		t.Fatal("lost EOF")
	}
	x := s
	x.AdmissionSHA = ""
	if _, e := get(x, frames); e == nil {
		t.Fatal("unbound reservation")
	}
	if b, _ := json.Marshal(ev); strings.Contains(string(b), s.Session) || strings.Contains(string(b), s.ClientID) {
		t.Fatal("raw identity exposed")
	}
}
