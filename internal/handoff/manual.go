// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Manual is an owner-edited document. Source and Destination are descriptive
// labels, not an attested transcript, target credential or permission to execute.
const ManualKind = "orbitrun.manual.v1"
const manualTitle = "# OrbitRun manual handoff v1"
const manualScope = "Scope: User-reviewed context only. No automatic send, session import or permission to execute."
const MaxManualDocument = MaxContext + 4096

var ErrManual = errors.New("manual handoff: invalid, ambiguous, or possibly sensitive content")
var ErrManualIntegrity = errors.New("manual handoff: invalid format or checksum")

type Manual struct {
	Kind        string `json:"kind"`
	Source      Source `json:"source"`
	Destination Source `json:"destination"`
	Text        string `json:"text"`
	Digest      string `json:"digest"`
	Document    string `json:"document"`
}

func ManualMarker(b []byte) bool {
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	return bytes.HasPrefix(b, []byte("# OrbitRun manual handoff"))
}
func manualName(s string, model bool) bool {
	if !ValidName(s) || !utf8.ValidString(s) || ContainsSecret(s) {
		return false
	}
	hasName := false
	for _, r := range s {
		hasName = hasName || unicode.IsLetter(r) || unicode.IsDigit(r)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-._:/+@", r) && !(r == ' ' && !model) {
			return false
		}
	}
	return hasName
}
func manualDestination(s Source) bool {
	if !manualName(s.Provider, false) || !manualName(s.Model, true) || !strings.ContainsAny(s.Model, "0123456789") {
		return false
	}
	aliases := map[string]bool{"auto": true, "automatic": true, "any": true, "default": true, "latest": true, "inherit": true}
	if aliases[strings.ToLower(s.Provider)] {
		return false
	}
	for _, tok := range strings.FieldsFunc(strings.ToLower(s.Model), func(r rune) bool { return strings.ContainsRune("-._:/+@", r) }) {
		if aliases[tok] {
			return false
		}
	}
	return true
}
func validReviewed(s string) bool {
	if len(s) > MaxContext || strings.TrimSpace(s) == "" || !utf8.ValidString(s) || ContainsSecret(s) {
		return false
	}
	for _, r := range s {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)) {
			return false
		}
	}
	return true
}
func NewManual(source, destination Source, text string) (Manual, error) {
	// Normalise only the conventional cross-platform line ending; blank lines,
	// trailing spaces and all reviewed text remain covered by the checksum.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !manualName(source.Provider, false) || !manualName(source.Model, true) || !manualDestination(destination) || !validReviewed(text) {
		return Manual{}, ErrManual
	}
	from, _ := json.Marshal(source)
	to, _ := json.Marshal(destination)
	prefix := manualTitle + "\nSource label: " + string(from) + "\nDestination label: " + string(to) + "\n" + manualScope + "\n"
	sum := sha256.Sum256([]byte(prefix + "\n" + text))
	digest := hex.EncodeToString(sum[:])
	doc := prefix + "SHA-256: " + digest + "\n\n" + text
	return Manual{Kind: ManualKind, Source: source, Destination: destination, Text: text, Digest: digest, Document: doc}, nil
}

// ReadManual accepts only the complete, canonical, integrity-checked document.
// An unkeyed SHA-256 detects content/label changes; it does NOT authenticate its
// author, prove a remote paste, a provider response, or hidden native history.
func ReadManual(b []byte) (Manual, error) {
	if len(b) > 2*MaxManualDocument+3 || !utf8.Valid(b) || !ManualMarker(b) {
		return Manual{}, ErrManualIntegrity
	}
	normalized := strings.ReplaceAll(string(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})), "\r\n", "\n")
	if len(normalized) > MaxManualDocument {
		return Manual{}, ErrManualIntegrity
	}
	header, body, ok := strings.Cut(normalized, "\n\n")
	if !ok {
		return Manual{}, ErrManualIntegrity
	}
	h := strings.Split(header, "\n")
	if len(h) != 5 || h[0] != manualTitle || h[3] != manualScope || !strings.HasPrefix(h[4], "SHA-256: ") {
		return Manual{}, ErrManualIntegrity
	}
	fq, found := strings.CutPrefix(h[1], "Source label: ")
	tq, has := strings.CutPrefix(h[2], "Destination label: ")
	var from, to Source
	if !found || !has || json.Unmarshal([]byte(fq), &from) != nil || json.Unmarshal([]byte(tq), &to) != nil {
		return Manual{}, ErrManualIntegrity
	}
	result, err := NewManual(from, to, body)
	if err != nil || normalized != result.Document {
		return Manual{}, ErrManualIntegrity
	}
	return result, nil
}
