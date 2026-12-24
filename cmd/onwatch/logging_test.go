package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"
)

type failedLogSink struct {
	slog.Handler
	err error
}

func (s failedLogSink) Enabled(context.Context, slog.Level) bool  { return true }
func (s failedLogSink) Handle(context.Context, slog.Record) error { return s.err }

func TestDualHandlerReportsBothErrors(t *testing.T) {
	file, stdout := errors.New("file"), errors.New("stdout")
	h := dualHandler{failedLogSink{err: file}, failedLogSink{err: stdout}}
	err := h.Handle(t.Context(), slog.Record{})
	if !errors.Is(err, file) || !errors.Is(err, stdout) {
		t.Fatal("missing sink failure", err)
	}
}

func TestParsePIDRecord(t *testing.T) {
	for _, tt := range []struct {
		value     string
		pid, port int
	}{
		{"100", 100, 0}, {"123:9211\n", 123, 9211}, {"invalid", 0, 0}, {"-10:65536", 0, 0}, {"222:invalid", 222, 0}, {"invalid:9211", 0, 9211},
	} {
		pid, port := parsePIDRecord([]byte(tt.value))
		if pid != tt.pid || port != tt.port {
			t.Errorf("parsePIDRecord(%q) = %d,%d", tt.value, pid, port)
		}
	}
}
