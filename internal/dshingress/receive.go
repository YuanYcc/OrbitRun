// SPDX-License-Identifier: AGPL-3.0-only

// Package dshingress recognizes one input accepted by an already captured, exclusive,
// fresh DeepSeek Harness SDK stdio operation. It never opens a transport, session,
// file, credential or database. Only connect it to the trusted native owner:
// arbitrary JSON/exports, a current/latest session or a transcript pasted by a user
// are NOT evidence. It does not make DSH executable or a budget authority.
package dshingress

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"regexp"
	"strconv"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
)

var ErrUnknown = errors.New("dsh_original_ingress_unconfirmed_no_retry")
var name = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
var nativeMessageID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var opID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var sha = regexp.MustCompile(`^[a-f0-9]{64}$`)

const maxFrame = 512 << 10
const maxBytes = 8 << 20
const maxFrames = 4096

// Scope comes from the original supervised route, never from the renderer. ClientID
// is a random, single-use OrbitRun string JSON-RPC id, *not* DSH's server MessageId.
// The owner records the pre-send fence, dedicated session and receiver before any
// prompt byte; it must enforce a single target operation, not merely choose this ID.
type Scope struct{ Session, ClientID, Provider, Model, InputSHA, AdmissionSHA string }
type Frame struct {
	Outbound bool
	Bytes    []byte
}

// FullExchange enumerates the privacy projection of ALL original client+server frames, in observed order,
// from immediately after the owned initialization through actual EOF, without
// filters, synthetic close markers, resubmission or contacting DSH. Do not persist
// private wire bytes for this purpose: project at the original owned boundary.
type FullExchange func(context.Context, func(Frame) error) error

// Evidence contains only identities hashed for the local ledger, no text or private
// provider material. TurnSHA binds the real numerical turn to its original session.
type Evidence struct {
	facts    Facts
	observed bool
}
type Facts struct{ CompleteIngressSHA, MessageSHA, NativeMessageSHA, InputSHA, SessionSHA, TurnSHA, AdmissionSHA, Provider, Model string }

// Facts returns an immutable copy, never a mutable or serializable grant.
func (e Evidence) Facts() (Facts, bool) { return e.facts, e.observed }

type wire struct {
	JSONRPC               string
	ID                    json.RawMessage
	Method                string
	Params, Result, Error json.RawMessage
}
type block struct {
	Type string
	Text *string
}
type msg struct {
	ID, Role string
	Source   struct{ Kind string }
	Content  []json.RawMessage
}
type nativeEvent struct {
	Seq  *uint64
	Type string
	Data json.RawMessage
}
type obs struct {
	s                                                                   Scope
	h                                                                   hash.Hash
	frames, bytes                                                       int
	next                                                                uint64
	sent, ack, wait, waited, shutdown, shut, advanced, ended, modelSeen bool
	inboxID, userID, ackID                                              string
	turn                                                                uint64
}

func exactModel(s string) bool {
	if !strings.ContainsAny(s, "0123456789") {
		return false
	}
	for _, k := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune("-:._", r) }) {
		switch k {
		case "auto", "default", "latest", "inherit":
			return false
		}
	}
	return true
}

// ACKDigest joins the provider-generated enqueue ID to the later, independently observed
// session-native turn. It is not the enqueue response alone or an idempotency key.
func (f Facts) ACKDigest() string {
	b, _ := json.Marshal([]string{"orbitrun:dsh-original-native-ack:v1", f.AdmissionSHA, f.MessageSHA, f.NativeMessageSHA, f.InputSHA, f.SessionSHA, f.TurnSHA})
	return digest(string(b))
}
func digest(s string) string { return dispatchadapter.TextDigest(s) }
func noFields(b json.RawMessage) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(b, &m) == nil && m != nil && len(m) == 0
}
func read(b json.RawMessage, v any) bool {
	return len(b) > 0 && string(b) != "null" && json.Unmarshal(b, v) == nil
}

// Length-delimited typed JSON facts avoid concatenation ambiguities. Do not hash
// arbitrary event bodies, reasoning, assistant output, credentials or tool arguments.
func (o *obs) fact(parts ...any) { b, _ := json.Marshal(parts); o.h.Write(b); o.h.Write([]byte{'\n'}) }

func legibleInput(blocks []json.RawMessage, expected string) bool {
	if len(blocks) != 1 {
		return false
	}
	var fields map[string]json.RawMessage
	var b block
	return read(blocks[0], &fields) && len(fields) == 2 && fields["text"] != nil && fields["type"] != nil && read(blocks[0], &b) && b.Type == "text" && b.Text != nil && len(*b.Text) > 0 && len(*b.Text) <= 32768 && digest(*b.Text) == expected
}
func (o *obs) user(m msg) bool {
	return nativeMessageID.MatchString(m.ID) && m.Role == "user" && m.Source.Kind == "user" && legibleInput(m.Content, o.s.InputSHA)
}

func (o *obs) send(w wire, id string) bool {
	if len(w.Result) != 0 || len(w.Error) != 0 || id == "" {
		return false
	}
	var p struct {
		SessionID     string
		ContentBlocks []json.RawMessage
	}
	switch w.Method {
	case "session/prompt":
		var fields map[string]json.RawMessage
		if o.sent || id != o.s.ClientID || !read(w.Params, &p) || !read(w.Params, &fields) || len(fields) != 2 || p.SessionID != o.s.Session || !legibleInput(p.ContentBlocks, o.s.InputSHA) {
			return false
		}
		o.sent = true
	case "session/wait":
		var fields map[string]json.RawMessage
		if !o.ack || o.wait || id != o.s.ClientID+":wait" || !read(w.Params, &p) || !read(w.Params, &fields) || len(fields) != 1 || p.SessionID != o.s.Session {
			return false
		}
		o.wait = true
	case "shutdown":
		if !o.waited || o.shutdown || id != o.s.ClientID+":close" || (len(w.Params) != 0 && !noFields(w.Params)) {
			return false
		}
		o.shutdown = true
	default:
		return false
	}
	o.fact("out", w.Method, digest(id))
	return true
}
func (o *obs) response(w wire, id string) bool {
	if !o.sent || w.Method != "" || len(w.Params) != 0 || len(w.Error) != 0 || len(w.Result) == 0 {
		return false
	}
	switch id {
	case o.s.ClientID:
		var r struct{ MessageID string }
		if o.ack || !read(w.Result, &r) || !nativeMessageID.MatchString(r.MessageID) {
			return false
		}
		o.ack, o.ackID = true, r.MessageID
		o.fact("ack", digest(id), digest(r.MessageID))
	case o.s.ClientID + ":wait":
		if !o.wait || o.waited || !o.ended || !noFields(w.Result) {
			return false
		}
		o.waited = true
		o.fact("wait-done")
	case o.s.ClientID + ":close":
		if !o.shutdown || o.shut || !noFields(w.Result) {
			return false
		}
		o.shut = true
		o.fact("shutdown-ack")
	default:
		return false
	}
	return true
}
func (o *obs) event(e nativeEvent) bool {
	if e.Seq == nil || *e.Seq != o.next || !nameEvent.MatchString(e.Type) || len(e.Data) == 0 {
		return false
	}
	o.next++
	o.fact("event", *e.Seq, e.Type)
	switch e.Type {
	case "agent/inbox/spliced":
		// The insertion and later step admission are different native facts; neither
		// alone proves acceptance for this RPC. A requeue or second insert is ambiguous.
		var v struct {
			Inserted *[]msg
			Target   string
			Outcome  json.RawMessage
		}
		if !read(e.Data, &v) || v.Inserted == nil || (v.Target != "next-turn" && v.Target != "next-step") || len(v.Outcome) != 0 {
			return false
		}
		for _, m := range *v.Inserted {
			if o.inboxID != "" || !o.user(m) {
				return false
			}
			o.inboxID = m.ID
			o.fact("insert", digest(m.ID), o.s.InputSHA)
		}
	case "turn/start":
		var v struct{ Turn *uint64 }
		if !read(e.Data, &v) || v.Turn == nil || *v.Turn > 9007199254740991 || o.advanced {
			return false
		}
		o.advanced, o.turn = true, *v.Turn
		o.fact("turn", o.turn)
	case "user/message":
		var m msg
		if o.inboxID == "" || !o.advanced || o.ended || o.userID != "" || !read(e.Data, &m) || !o.user(m) || m.ID != o.inboxID {
			return false
		}
		o.userID = m.ID
		o.fact("admitted", digest(m.ID), o.turn, o.s.InputSHA)
	case "assistant/message":
		// Only route metadata is read; do not extract content/raw stream/reasoning.
		var v struct {
			Turn    *uint64
			Message struct {
				Role   string
				Source struct{ Kind, Provider, Model string }
			}
		}
		if !read(e.Data, &v) || v.Turn == nil || !o.advanced || o.ended || o.userID == "" || *v.Turn != o.turn || v.Message.Role != "assistant" || v.Message.Source.Kind != "model" || v.Message.Source.Provider != o.s.Provider || v.Message.Source.Model != o.s.Model {
			return false
		}
		o.modelSeen = true
		o.fact("actual-model", o.s.Provider, o.s.Model, o.turn)
	case "turn/end":
		var v struct {
			Turn   *uint64
			Reason struct{ Kind string }
		}
		if !read(e.Data, &v) || v.Turn == nil || !o.advanced || o.ended || o.userID == "" || !o.modelSeen || *v.Turn != o.turn || v.Reason.Kind != "completed" {
			return false
		}
		o.ended = true
		o.fact("terminal", o.turn, "completed")
	case "request/header", "request/context", "system/message", "developer/message", "step/start", "step/end", "tool/call", "tool/result":
		// These are not ingress. Do not inspect their private payloads.
	default:
		// Unknown plugin provenance, new event vocabulary, retry/compaction/seed
		// or extra activity requires explicit review of that runtime before support.
		return false
	}
	return true
}

var nameEvent = regexp.MustCompile(`^[a-z][a-z0-9_/-]{0,80}$`)

func (o *obs) observe(f Frame) bool {
	o.frames++
	o.bytes += len(f.Bytes)
	if o.frames > maxFrames || o.bytes > maxBytes || o.shut || !dispatchadapter.UnambiguousObject(f.Bytes, maxFrame) {
		return false
	}
	var w wire
	if !read(f.Bytes, &w) || w.JSONRPC != "2.0" {
		return false
	}
	var id string
	if len(w.ID) > 0 && (!read(w.ID, &id) || id == "") {
		return false
	}
	if f.Outbound {
		return o.send(w, id)
	}
	if id != "" {
		return o.response(w, id)
	}
	if !o.sent || len(w.Result) > 0 || len(w.Error) > 0 {
		return false
	}
	switch w.Method {
	case "session.event":
		var p struct {
			SessionID string
			Event     nativeEvent
		}
		return read(w.Params, &p) && p.SessionID == o.s.Session && !o.waited && o.event(p.Event)
	case "session.status":
		var p struct{ SessionID, Status string }
		if !read(w.Params, &p) || p.SessionID != o.s.Session || (p.Status != "running" && p.Status != "idle") {
			return false
		}
		o.fact("status", p.Status)
		return true
	default:
		return false
	}
}

// Read is intentionally conservative: one isolated root session, one ordinary
// plaintext prompt, no foreign writers, no compaction/extra turns, no reroutes.
// A dropped ACK, gap, external effect, short stream, extra sender or second
// admission fails closed, even for apparently identical prompt text. Never retry.
func Read(ctx context.Context, s Scope, original FullExchange) (Evidence, error) {
	var no Evidence
	if ctx == nil || ctx.Err() != nil || original == nil || !name.MatchString(s.Session) || !opID.MatchString(s.ClientID) || strings.Trim(s.ClientID, "0") == "" || !name.MatchString(s.Provider) || !name.MatchString(s.Model) || !sha.MatchString(s.InputSHA) || !sha.MatchString(s.AdmissionSHA) || strings.Trim(s.AdmissionSHA, "0") == "" || !exactModel(s.Model) {
		return no, ErrUnknown
	}
	o := obs{s: s, h: sha256.New()}
	o.fact("orbitrun:dsh-b3-ingress:v1", digest(s.Session), digest(s.ClientID), s.Provider, s.Model, s.InputSHA, s.AdmissionSHA)
	good := true
	err := original(ctx, func(f Frame) error {
		if !good || ctx.Err() != nil || !o.observe(f) {
			good = false
			return ErrUnknown
		}
		return nil
	})
	if err != nil || !good || ctx.Err() != nil || !o.shut || !o.waited || o.ackID == "" || o.ackID != o.userID || o.ackID != o.inboxID || !o.modelSeen || !o.ended {
		return no, ErrUnknown
	}
	return Evidence{Facts{hex.EncodeToString(o.h.Sum(nil)), digest(s.ClientID), digest(o.ackID), s.InputSHA, digest(s.Session), digest("orbitrun:dsh-native-turn:v1\x00" + s.Session + "\x00" + strconv.FormatUint(o.turn, 10)), s.AdmissionSHA, s.Provider, s.Model}, true}, nil
}
