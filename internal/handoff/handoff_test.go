package handoff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportAndVerify(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(src, []byte("finish the parser\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pkg")
	err := Export(Request{
		Task:      "Finish the parser and leave the quota decision in budget.json.",
		OutputDir: out,
		Files:     []string{src},
		Now:       time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(out); err != nil {
		t.Fatal(err)
	}
	task, err := os.ReadFile(filepath.Join(out, "task.md"))
	if err != nil || !strings.Contains(string(task), "parser") {
		t.Fatalf("task %s err %v", task, err)
	}
	budget, err := os.ReadFile(filepath.Join(out, "budget.json"))
	if err != nil || !strings.Contains(string(budget), `"status": "unknown"`) {
		t.Fatalf("budget %s", budget)
	}
}

func TestExportRefusesSecretAndLeavesNoPackage(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "leak.txt")
	if err := os.WriteFile(src, []byte("api_key=sk-abcdefghijklmnopqrstuvwxyz\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pkg")
	err := Export(Request{Task: "carry this file", OutputDir: out, Files: []string{src}})
	if err == nil {
		t.Fatal("export accepted a secret")
	}
	if strings.Contains(err.Error(), "sk-abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("error echoed the secret: %v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatal("package directory was left behind after a refusal")
	}
}

func TestExportRefusesCookieAndHighEntropyToken(t *testing.T) {
	dir := t.TempDir()
	cookie := filepath.Join(dir, "cookie.txt")
	if err := os.WriteFile(cookie, []byte("Cookie: sessionid=Q9xK2mN4pL7vR1sT8wY3zA6bC0dE\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pkg")
	err := Export(Request{Task: "notes", OutputDir: out, Files: []string{cookie}})
	if err == nil {
		t.Fatal("cookie was exported")
	}
	if strings.Contains(err.Error(), "sessionid") {
		t.Fatalf("error echoed the cookie: %v", err)
	}

	token := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(token, []byte("cache aB3dE6fG9hJ2kL5mN8pQ1rS4tU7vW0xY\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "notes", OutputDir: filepath.Join(dir, "pkg2"), Files: []string{token}}); err == nil {
		t.Fatal("high-entropy token was exported")
	}

	sha := filepath.Join(dir, "sha.txt")
	if err := os.WriteFile(sha, []byte("commit 0123456789abcdef0123456789abcdef01234567\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "a git sha is not a credential", OutputDir: filepath.Join(dir, "pkg3"), Files: []string{sha}}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyDetectsTamper(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(src, []byte("alpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pkg")
	if err := Export(Request{Task: "alpha", OutputDir: out, Files: []string{src}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "context", "notes.txt"), []byte("beta\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(out); err == nil {
		t.Fatal("verify accepted a changed file")
	}
}
