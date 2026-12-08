// Package redact removes secret-shaped text from log records before they are
// written. It does not try to detect every private value. It catches the
// shapes that show up when a token, cookie, or key is formatted into a log
// line, and it leaves an obvious marker in their place.
package redact

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
)

const marker = "[redacted]"

var patterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9\-._~+/]{12,}=*`),
	regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
	regexp.MustCompile(`xai-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{20,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}`),
	regexp.MustCompile(`(?i)(api[_-]?key|secret|access[_-]?token|refresh[_-]?token|password|authorization|cookie)\s*([:=])\s*([^\s,;]{6,})`),
}

// Redact returns s with secret-shaped substrings replaced.
func Redact(s string) string {
	if s == "" {
		return s
	}
	out := s
	for i, p := range patterns {
		if i == len(patterns)-1 {
			out = p.ReplaceAllString(out, `${1}${2}`+marker)
			continue
		}
		out = p.ReplaceAllString(out, marker)
	}
	return out
}

// Handler wraps next and redacts messages and string attributes.
type Handler struct {
	Next slog.Handler
}

// Wrap returns next, or a redacting handler around it.
func Wrap(next slog.Handler) slog.Handler {
	if next == nil {
		return nil
	}
	return Handler{Next: next}
}

func (h Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.Next.Enabled(ctx, level)
}

func (h Handler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, Redact(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redactAttr(a))
		return true
	})
	return h.Next.Handle(ctx, out)
}

func (h Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	cleaned := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		cleaned[i] = redactAttr(a)
	}
	return Handler{Next: h.Next.WithAttrs(cleaned)}
}

func (h Handler) WithGroup(name string) slog.Handler {
	return Handler{Next: h.Next.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(Redact(a.Value.String()))
	case slog.KindGroup:
		group := a.Value.Group()
		cleaned := make([]slog.Attr, len(group))
		for i, g := range group {
			cleaned[i] = redactAttr(g)
		}
		a.Value = slog.GroupValue(cleaned...)
	case slog.KindAny:
		if s, ok := a.Value.Any().(string); ok {
			a.Value = slog.StringValue(Redact(s))
		} else if err, ok := a.Value.Any().(error); ok && err != nil {
			a.Value = slog.StringValue(Redact(err.Error()))
		}
	}
	if looksSecretKey(a.Key) && a.Value.Kind() == slog.KindString && a.Value.String() != "" && a.Value.String() != marker {
		a.Value = slog.StringValue(marker)
	}
	return a
}

func looksSecretKey(key string) bool {
	k := strings.ToLower(key)
	switch k {
	case "api_key", "apikey", "token", "access_token", "refresh_token", "password", "secret", "authorization", "cookie", "cookies":
		return true
	default:
		return strings.Contains(k, "api_key") || strings.Contains(k, "secret") || strings.HasSuffix(k, "_token")
	}
}
