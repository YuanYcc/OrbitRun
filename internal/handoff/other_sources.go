// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

type vendorBlock struct {
	Type, Text string
	Thought    bool
}

func blocksText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		parts = []json.RawMessage{raw}
	}
	var out []string
	for _, p := range parts {
		var b vendorBlock
		if json.Unmarshal(p, &s) == nil {
			out = append(out, s)
			continue
		}
		if json.Unmarshal(p, &b) == nil && !b.Thought && (b.Type == "" || b.Type == "text" || b.Type == "input_text" || b.Type == "output_text") {
			out = append(out, b.Text)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

type otherRecord struct {
	Type, ID, Model, SessionID, ProjectHash string
	IsSidechain                             bool
	Content                                 json.RawMessage
	Message                                 struct {
		Role, Model string
		Content     json.RawMessage
	}
	Payload struct {
		Type, ID, Role, Model, Message, ModelProvider string
		Content                                       json.RawMessage
	}
}

func push(out *Conversation, role, text string, source *Source) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if role == "assistant" {
		if source == nil || !ValidName(source.Provider) || !ValidName(source.Model) {
			return
		}
		if !slices.Contains(out.Sources, *source) {
			out.Sources = append(out.Sources, *source)
		}
	}
	out.Messages = append(out.Messages, Message{Role: role, Text: text, Model: source})
}
func readOther(data []byte) (Conversation, error) {
	var out Conversation
	var gemini struct {
		SessionID, ProjectHash string
		Messages               []otherRecord
	}
	if json.Unmarshal(data, &gemini) == nil && ValidName(gemini.SessionID) && gemini.ProjectHash != "" && len(gemini.Messages) > 0 {
		out.Session = gemini.SessionID
		for _, m := range gemini.Messages {
			pushGemini(&out, m)
		}
		return out, IsValid(out)
	}
	scan := bufio.NewScanner(bytes.NewReader(data))
	scan.Buffer(make([]byte, 32<<10), MaxArchive)
	codex, geminiLog := false, false
	var active, provider string
	for scan.Scan() {
		var m otherRecord
		raw := bytes.TrimSpace(scan.Bytes())
		if len(raw) == 0 {
			continue
		}
		if json.Unmarshal(raw, &m) != nil {
			return Conversation{}, errors.New("invalid source")
		}
		if m.Type == "" && m.SessionID != "" && m.ProjectHash != "" {
			geminiLog = true
			out.Session = m.SessionID
			continue
		}
		if m.Type == "session_meta" && m.Payload.ID != "" {
			codex = true
			out.Session = m.Payload.ID
			provider = m.Payload.ModelProvider
			if provider == "" {
				provider = "Codex"
			}
			continue
		}
		if codex {
			switch m.Type {
			case "turn_context":
				active = m.Payload.Model
			case "event_msg":
				// Only the user_message events identify a visible user input; skip injected context.
				if m.Payload.Type == "user_message" {
					push(&out, "user", m.Payload.Message, nil)
				}
			case "response_item":
				if m.Payload.Type == "message" && m.Payload.Role == "assistant" {
					push(&out, "assistant", blocksText(m.Payload.Content), &Source{Provider: provider, Model: active})
				}
			}
		} else if m.SessionID != "" && m.Message.Role == m.Type && !m.IsSidechain {
			out.Session = m.SessionID
			if m.Type == "user" {
				push(&out, "user", blocksText(m.Message.Content), nil)
			}
			if m.Type == "assistant" {
				push(&out, "assistant", blocksText(m.Message.Content), &Source{"Claude Code", m.Message.Model})
			}
		} else if m.Type == "gemini" || geminiLog {
			geminiLog = true
			pushGemini(&out, m)
		}
		if len(out.Messages) > 800 {
			return Conversation{}, errors.New("context too long")
		}
	}
	if err := scan.Err(); err != nil {
		return Conversation{}, err
	}
	if geminiLog && (bytes.Contains(data, []byte(`"$rewindTo"`)) || bytes.Contains(data, []byte(`"$patch"`))) {
		return Conversation{}, errors.New("Gemini journal requires a materialized session export")
	}
	return out, IsValid(out)
}

func pushGemini(out *Conversation, m otherRecord) {
	if m.Type == "user" {
		push(out, "user", blocksText(m.Content), nil)
	}
	if m.Type == "gemini" {
		push(out, "assistant", blocksText(m.Content), &Source{"Gemini CLI", m.Model})
	}
}
