package redact

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactTokenShapes(t *testing.T) {
	in := "auth failed bearer sk-ant-api03-abcdefghijklmnopqrstuvwxyz and ghp_abcdefghijklmnopqrstuvwxyz1234"
	out := Redact(in)
	if strings.Contains(out, "sk-ant-") || strings.Contains(out, "ghp_") || strings.Contains(out, "bearer sk") {
		t.Fatalf("secret survived: %s", out)
	}
	if !strings.Contains(out, marker) {
		t.Fatalf("marker missing: %s", out)
	}
}

func TestRedactAssignmentDoesNotKeepTheValue(t *testing.T) {
	out := Redact("api_key=supersecretvalue")
	if strings.Contains(out, "supersecretvalue") {
		t.Fatalf("value survived: %s", out)
	}
	if !strings.Contains(out, "api_key=") || !strings.Contains(out, marker) {
		t.Fatalf("assignment shape lost: %s", out)
	}
}

func TestRedactLeavesOrdinaryProse(t *testing.T) {
	in := "refresh the token handling in the dashboard"
	if Redact(in) != in {
		t.Fatalf("prose changed: %s", Redact(in))
	}
}

func TestHandlerRedactsAttributes(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(Wrap(slog.NewTextHandler(&buf, nil)))
	logger.Info("request", "authorization", "Bearer abcdefghijklmnop", "api_key", "sk-1234567890abcdef")
	got := buf.String()
	if strings.Contains(got, "abcdefghijklmnop") || strings.Contains(got, "sk-1234567890abcdef") {
		t.Fatalf("log kept a secret: %s", got)
	}
	if !strings.Contains(got, marker) {
		t.Fatalf("log missing marker: %s", got)
	}
}
