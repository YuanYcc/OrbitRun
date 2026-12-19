// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"bytes"
	"strings"
	"testing"
)

func TestManualReviewedDataRoundTrip(t *testing.T) {
	a := Source{"Codex", "source-v1"}
	b := Source{"Local Studio", "chosen/v2.1"}
	msg := "公开交接\nDo not send the original transcript.\n\n> owner text\t   \n"
	p, e := NewManual(a, b, msg)
	if e != nil || p.Text != msg || len(p.Digest) != 64 || p.Document == "" {
		t.Fatal(p, e)
	}
	for _, doc := range []string{p.Document, strings.ReplaceAll(p.Document, "\n", "\r\n"), "\ufeff" + p.Document} {
		q, e := ReadManual([]byte(doc))
		if e != nil || q != p {
			t.Fatal(q, e)
		}
	}
	for _, broken := range []string{p.Document + " ", strings.Replace(p.Document, "chosen/v2.1", "other-v2", 1), strings.Replace(p.Document, "source-v1", "source-v2", 1), strings.Replace(p.Document, p.Digest, strings.Repeat("a", 64), 1), strings.Replace(p.Document, "\nScope:", "\nOther: hidden\nScope:", 1), strings.Replace(p.Document, `"model":"source-v1"`, `"model":"before","model":"source-v1"`, 1)} {
		if _, e := ReadManual([]byte(broken)); e == nil {
			t.Fatal("accepted changed document")
		}
	}
}
func TestManualRejectsAmbiguityButAllowsRedaction(t *testing.T) {
	a := Source{"Claude Code", "claude-example-1"}
	b := Source{"Codex", "model-2"}
	for _, bad := range []string{"", "auto", "alias-only", "...", "model-latest", "model *", "bad\nfield", "x\u202emodel"} {
		if _, e := NewManual(a, Source{b.Provider, bad}, "text"); e == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"", " \t\n", "password: fakecredentiallong12", "ok\x00bad", strings.Repeat("z", MaxContext+1), string([]byte{0xff})} {
		if _, e := NewManual(a, b, bad); e == nil {
			t.Fatal("accepted invalid reviewed note")
		}
	}
	if _, e := NewManual(Source{"untrusted\nlabel", "abc"}, b, "ok"); e == nil {
		t.Fatal("multiline label")
	}
	if _, e := NewManual(a, b, "credentials removed by author."); e != nil {
		t.Fatal(e)
	}
	if ManualMarker([]byte("normal context")) {
		t.Fatal("unexpected marker")
	}
	if _, e := ReadManual(bytes.Repeat([]byte{'x'}, MaxManualDocument+1)); e == nil {
		t.Fatal("oversize")
	}
}
