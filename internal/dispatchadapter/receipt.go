// SPDX-License-Identifier: AGPL-3.0-only
package dispatchadapter

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

type Status string

const (
	NeedsEvidence      Status = "needs-evidence"
	NativeFailure      Status = "native-reported-failure"
	NativeTurnFinished Status = "native-turn-finished"
)

var ErrEvidence = errors.New("native adapter: incomplete, contradictory, or untrusted evidence")

type Receipt struct {
	RunID                                          string
	Platform                                       Platform
	SessionID                                      string // native session, not an OrbitRun reservation ID
	Status                                         Status
	NativeSessionObserved, AssistantOutputObserved bool
	EvidenceID                                     string // run-scoped correlation value, not a provider signature
	OutputDigest                                   string // exact final assistant reply hash, never transcript text
	ObservedModel                                  string // blank for a Codex JSONL stream that does not attest model identity
}

// Observation must be supplied by the broker owning this unique child PID/pipes and
// durable run reservation. Do not pass task content, stderr, or a reopened transcript.
// Exited distinguishes real wait(2) from an unread or still-running stdout stream.
type Observation struct {
	RunID    string
	Exited   bool
	ExitCode int
	Stdout   io.Reader
}

const (
	maxTotal  = 4 << 20
	maxLine   = 256 << 10
	maxEvents = 8192
)

type row struct {
	UserID     string                       `json:"user_message_uuid"`
	UserIDs    []string                     `json:"user_message_uuids"`
	UUID       string                       `json:"uuid"`
	Origin     *struct{ Kind string }       `json:"origin"`
	ModelUsage map[string]json.RawMessage   `json:"modelUsage"`
	Type       string                       `json:"type"`
	Subtype    string                       `json:"subtype"`
	Session    string                       `json:"session_id"`
	Thread     string                       `json:"thread_id"`
	Parent     *string                      `json:"parent_tool_use_id"`
	IsError    *bool                        `json:"is_error"`
	Result     *string                      `json:"result"`
	Model      string                       `json:"model"`
	Item       *struct{ Type, Text string } `json:"item"`
	Message    *struct {
		Model   string
		Content []struct{ Type, Text string }
	} `json:"message"`
	Usage *struct {
		Input  *int64 `json:"input_tokens"`
		Output *int64 `json:"output_tokens"`
	} `json:"usage"`
}

func (p Plan) Observe(o Observation) (Receipt, error) {
	return p.Watch(o, nil)
}

// Watch also emits safe intermediate progress from the reserved process. It may be used
// with an io.Pipe and a process waiter. A session or reply event is NOT proof the
// user's task is verified or that a particular amount has been billed. Use Observe
// on the complete captured stream after wait for a terminal receipt.
func (p Plan) Watch(o Observation, onProgress func(Receipt)) (Receipt, error) {
	r := Receipt{RunID: p.run, Platform: p.target.Platform, Status: NeedsEvidence}
	stamp := func(stage string) Receipt {
		copy := r
		raw, _ := json.Marshal([]string{"orbitrun-native-receipt-v1", p.run, p.binding, p.grant, string(p.target.Platform), p.target.Account, p.target.Model, p.target.Workspace, stage, r.SessionID})
		h := sha256.Sum256(raw)
		copy.EvidenceID = hex.EncodeToString(h[:])
		return copy
	}
	fail := func() (Receipt, error) { r.Status = NeedsEvidence; return r, ErrEvidence }
	if p.run == "" || o.RunID != p.run || o.Stdout == nil {
		return fail()
	}
	in := &io.LimitedReader{R: o.Stdout, N: maxTotal + 1}
	s := bufio.NewScanner(in)
	s.Buffer(make([]byte, 4096), maxLine)
	var started, ended, bad bool
	count := 0
	setSession := func(id string) bool {
		if !validSessionID(id) || r.NativeSessionObserved || (p.mode == Resume && id != p.prior.ID) {
			return false
		}
		r.SessionID = id
		r.NativeSessionObserved = true
		return true
	}
	for s.Scan() {
		if len(s.Bytes()) == 0 {
			continue
		}
		count++
		if count > maxEvents || !utf8.Valid(s.Bytes()) || ended {
			return fail()
		}
		var e row
		if !distinctFields(s.Bytes()) || json.Unmarshal(s.Bytes(), &e) != nil || e.Type == "" {
			return fail()
		}
		beforeSession, beforeOutput := r.NativeSessionObserved, r.AssistantOutputObserved
		if p.target.Platform == Codex {
			switch e.Type {
			case "thread.started":
				if !setSession(e.Thread) {
					return fail()
				}
			case "turn.started":
				if !r.NativeSessionObserved || started {
					return fail()
				}
				started = true
			case "item.started", "item.updated", "item.completed":
				if !started || e.Item == nil {
					return fail()
				}
				if e.Type == "item.completed" && e.Item.Type == "agent_message" && strings.TrimSpace(e.Item.Text) != "" {
					r.AssistantOutputObserved = true
					r.OutputDigest = TextDigest(e.Item.Text)
				}
			case "turn.completed":
				if !started || !r.AssistantOutputObserved || e.Usage == nil || e.Usage.Input == nil || e.Usage.Output == nil || *e.Usage.Input < 0 || *e.Usage.Output <= 0 {
					return fail()
				}
				ended = true
			case "turn.failed":
				if !started {
					return fail()
				}
				ended = true
				bad = true
			case "error":
				return fail() // standalone stream errors can be reconnect notifications, not confirmed terminal failure
			default:
				return fail()
			}
		} else {
			if e.Parent != nil {
				return fail()
			} // nested agent/session is not acknowledged as the requested target
			if e.Type == "system" && e.Subtype == "init" {
				if !setSession(e.Session) || e.Model != p.target.Model {
					return fail()
				}
				started = true
				if onProgress != nil {
					onProgress(stamp("native-session"))
				}
				continue
			}
			if !started || e.Session != r.SessionID {
				return fail()
			}
			switch e.Type {
			case "user":
				if e.UUID != p.MessageID() {
					return fail()
				}
			case "system", "rate_limit_event": // never infer completion from auxiliary or user text
			case "assistant":
				if e.Message == nil || e.Message.Model != p.target.Model {
					return fail()
				}
				for _, x := range e.Message.Content {
					if x.Type == "text" && strings.TrimSpace(x.Text) != "" {
						r.AssistantOutputObserved = true
						r.ObservedModel = e.Message.Model
					}
				}
			case "result":
				own := p.MessageID()
				match := e.UserID == own
				if (e.UserID != "" && !match) || (e.Origin != nil && e.Origin.Kind != "human") {
					return fail()
				}
				for _, id := range e.UserIDs {
					if id != own {
						return fail()
					}
					match = true
				}
				if !match {
					return fail()
				}
				for model := range e.ModelUsage {
					if model != p.target.Model {
						return fail()
					}
				}
				if e.IsError == nil || e.Subtype == "" {
					return fail()
				}
				if *e.IsError || e.Subtype != "success" {
					if !*e.IsError || e.Subtype == "success" {
						return fail()
					}
					bad = true
				} else if !r.AssistantOutputObserved || e.Result == nil || strings.TrimSpace(*e.Result) == "" {
					return fail()
				} else {
					r.OutputDigest = TextDigest(*e.Result)
				}
				ended = true
			default:
				return fail()
			}
		}
		if onProgress != nil && (beforeSession != r.NativeSessionObserved || beforeOutput != r.AssistantOutputObserved) {
			if r.AssistantOutputObserved {
				onProgress(stamp("assistant-output"))
			} else {
				onProgress(stamp("native-session"))
			}
		}
	}
	if !o.Exited || s.Err() != nil || in.N == 0 || !ended || !r.NativeSessionObserved {
		return fail()
	}
	if bad {
		r.Status = NativeFailure
		return stamp("failed"), nil
	}
	if o.ExitCode != 0 {
		return fail()
	}
	r.Status = NativeTurnFinished
	return stamp("turn-finished"), nil
}

// Reject ambiguous duplicate (including case-folded) keys without retaining model text.
// Real events allow unknown fields; bounded nesting/bytes protect the local parser.
// UnambiguousObject validates a bounded UTF-8 protocol object, rejecting duplicate
// fields (including case-folded duplicates), trailing values and deep nesting.
func UnambiguousObject(data []byte, max int) bool {
	if len(data) == 0 || len(data) > max || !utf8.Valid(data) {
		return false
	}
	data = bytes.TrimSpace(data)
	return len(data) > 1 && data[0] == '{' && distinctFields(data)
}

func distinctFields(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 48 {
			return false
		}
		t, err := d.Token()
		if err != nil {
			return false
		}
		del, ok := t.(json.Delim)
		if !ok {
			return true
		}
		switch del {
		case '{':
			fields := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return false
				}
				s, ok := k.(string)
				if !ok {
					return false
				}
				s = strings.ToLower(s)
				if fields[s] {
					return false
				}
				fields[s] = true
				if !walk(depth + 1) {
					return false
				}
			}
		case '[':
			for d.More() {
				if !walk(depth + 1) {
					return false
				}
			}
		default:
			return false
		}
		_, err = d.Token()
		return err == nil
	}
	if !walk(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}
