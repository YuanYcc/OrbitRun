// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
)

const MaxArchive = 12 << 20
const MaxContext = 100 << 10

type Message struct {
	Role  string  `json:"role"`
	Text  string  `json:"text"`
	Model *Source `json:"model,omitempty"`
}
type Source struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}
type Conversation struct {
	Session  string    `json:"session,omitempty"`
	Sources  []Source  `json:"sources"`
	Messages []Message `json:"messages"`
}
type rawMessage struct {
	Source  struct{ Kind, Provider, Model string }
	Content []struct{ Type, Text string }
}
type event struct {
	Type, SurfaceOp, ID string
	Version             int
	Data                struct {
		Source  struct{ Kind string }
		Content []struct{ Type, Text string }
		Message rawMessage
		Header  struct {
			Config struct{ Provider, Model string }
		}
	}
}

var canonical = regexp.MustCompile(`^session(?:\.v[1-9][0-9]*)?\.jsonl$`)
var suspected = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[a-z0-9_]{16,}|github_pat_[a-z0-9_]{16,})|\b(authorization|bearer|api[_ -]?key|access[_ -]?token|refresh[_ -]?token|password|cookie)\s*(?:[:=]\s*|\s+)[\w+/=-]{12,})`)

func ContainsSecret(s string) bool { return suspected.MatchString(s) }
func ValidName(s string) bool {
	return len(s) > 0 && len(s) <= 128 && !strings.ContainsAny(s, "\x00\r\n\t") && strings.TrimSpace(s) == s
}

func ReadSource(data []byte) (Conversation, error) {
	if len(data) > MaxArchive {
		return Conversation{}, errors.New("archive too large")
	}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return Conversation{}, err
		}
		var top *zip.File
		for _, f := range zr.File {
			if path.Base(f.Name) != f.Name || !canonical.MatchString(f.Name) {
				continue
			}
			if top != nil {
				return Conversation{}, errors.New("multiple root session logs")
			}
			top = f
		}
		if top == nil || top.UncompressedSize64 > MaxArchive {
			return Conversation{}, errors.New("missing or too large root session log")
		}
		r, err := top.Open()
		if err != nil {
			return Conversation{}, err
		}
		defer r.Close()
		return readDSH(r)
	}
	var portable Conversation
	if err := json.Unmarshal(data, &portable); err == nil && len(portable.Sources) == 1 && IsValid(portable) == nil {
		return portable, nil
	}
	if c, err := readDSH(bytes.NewReader(data)); err == nil {
		return c, nil
	}
	return readOther(data)
}
func IsValid(c Conversation) error {
	if len(c.Sources) == 0 || len(c.Sources) > 32 || len(c.Messages) == 0 || len(c.Messages) > 800 {
		return errors.New("invalid sources or messages")
	}
	for _, s := range c.Sources {
		if !ValidName(s.Provider) || !ValidName(s.Model) {
			return errors.New("invalid source model")
		}
	}
	total := 0
	for _, m := range c.Messages {
		total += len(m.Text)
		if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Text) == "" || total > MaxContext {
			return errors.New("invalid or oversized context")
		}
	}
	return nil
}

// Select retains the source model's replies and their preceding user turns.
func Select(c Conversation, source Source) ([]Message, error) {
	if !slices.Contains(c.Sources, source) {
		return nil, errors.New("source not in conversation")
	}
	var out, pending []Message
	for _, m := range c.Messages {
		if m.Role == "user" {
			pending = append(pending, m)
			continue
		}
		if (m.Model != nil && *m.Model == source) || (m.Model == nil && len(c.Sources) == 1) {
			out = append(out, pending...)
			pending = nil
			out = append(out, m)
		} else {
			pending = nil
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no messages from selected model")
	}
	return out, nil
}

func readDSH(r io.Reader) (Conversation, error) {
	var out Conversation
	scan := bufio.NewScanner(io.LimitReader(r, MaxArchive+1))
	scan.Buffer(make([]byte, 32<<10), MaxArchive)
	var active Source
	total, read := 0, 0
	for n := 0; scan.Scan(); n++ {
		read += len(scan.Bytes()) + 1
		if read > MaxArchive {
			return Conversation{}, errors.New("session log too large")
		}
		var e event
		if json.Unmarshal(scan.Bytes(), &e) != nil {
			return Conversation{}, fmt.Errorf("invalid event on line %d", n+1)
		}
		if n == 0 {
			if e.Type != "session" || !ValidName(e.ID) || e.Version > 4 || e.Version < 0 {
				return Conversation{}, errors.New("unsupported DSH header")
			}
			out.Session = e.ID
			continue
		}
		if e.Type == "request/header" {
			active = Source{e.Data.Header.Config.Provider, e.Data.Header.Config.Model}
			continue
		}
		if e.SurfaceOp != "append" {
			continue
		}
		blocks, role := e.Data.Content, "user"
		var attributed *Source
		if e.Type == "user/message" {
			if e.Data.Source.Kind != "user" {
				continue
			}
		} else if e.Type == "assistant/message" {
			role = "assistant"
			blocks = e.Data.Message.Content
			source := Source{e.Data.Message.Source.Provider, e.Data.Message.Source.Model}
			if source.Model == "" {
				source = active
			}
			if ValidName(source.Provider) && ValidName(source.Model) {
				attributed = &source
				if !slices.Contains(out.Sources, source) {
					out.Sources = append(out.Sources, source)
				}
			}
		} else {
			continue
		}
		var plain []string
		for _, b := range blocks {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				plain = append(plain, b.Text)
			}
		}
		if len(plain) > 0 {
			text := strings.Join(plain, "\n")
			total += len(text)
			if total > MaxContext || len(out.Messages) >= 800 {
				return Conversation{}, errors.New("visible context is too large; explicitly shorten it before transfer")
			}
			out.Messages = append(out.Messages, Message{Role: role, Text: text, Model: attributed})
		}
	}
	if err := scan.Err(); err != nil {
		return Conversation{}, err
	}
	if err := IsValid(out); err != nil {
		return Conversation{}, err
	}
	return out, nil
}
