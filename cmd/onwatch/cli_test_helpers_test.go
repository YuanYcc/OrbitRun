package main

import (
	"io"
	"log/slog"
	"os"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}

	// Drain the pipe while fn runs: a pipe buffer is small (a few KB on
	// Windows), so a chatty fn would otherwise block forever on a full pipe.
	var out []byte
	var readErr error
	done := make(chan struct{})
	go func() {
		out, readErr = io.ReadAll(r)
		close(done)
	}()

	os.Stdout = w
	// Runs on every exit, including a t.Fatal inside fn. Close the writer
	// before the reader: on Windows closing a pipe handle waits for the
	// blocked read on it, which only ends once the writer is closed.
	defer func() {
		os.Stdout = oldStdout
		_ = w.Close()
		<-done
		_ = r.Close()
	}()

	fn()

	os.Stdout = oldStdout
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	<-done
	if readErr != nil {
		t.Fatalf("read stdout: %v", readErr)
	}
	return string(out)
}

func withStdin(t *testing.T, input string, fn func()) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdin-*.txt")
	if err != nil {
		t.Fatalf("create temp stdin file: %v", err)
	}
	if _, err := f.WriteString(input); err != nil {
		t.Fatalf("write temp stdin file: %v", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatalf("seek temp stdin file: %v", err)
	}

	oldStdin := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = oldStdin }()
	defer f.Close()

	fn()
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func setTestArgs(t *testing.T, args []string) {
	t.Helper()
	orig := os.Args
	os.Args = args
	t.Cleanup(func() { os.Args = orig })
}
