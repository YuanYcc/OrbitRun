package agents

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDesktopDSHWithoutPATHDoesNotReadSessionContents(t *testing.T) {
	home := t.TempDir()
	appdata := t.TempDir()
	f := filepath.Join(appdata, "@deepseek-ai", "dsh-desktop", "desktop", "settings.json")
	if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("invalid JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		if k == "APPDATA" {
			return appdata
		}
		return ""
	}
	if got := DetectDSH(home, env, func(string) bool { return false }); got == "" {
		t.Fatal("not detected")
	}
	rows, err := Monitor(home, env, func(string) bool { return false }, nil, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == deepSeekHarnessID && (r.Status != StatusNoSample || r.LocalUsage != nil || r.RemainingPercent != nil) {
			t.Fatal(r)
		}
	}
}
func TestDSHHomeRequiresOptInAndUsesOfficialOverride(t *testing.T) {
	path := t.TempDir()
	if err := os.Mkdir(filepath.Join(path, "sessions"), 0700); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		if k == "DSH_HOME" {
			return path
		}
		return ""
	}
	if got := DetectDSH("", env, nil); got == "" {
		t.Fatal("home was missed")
	}
	if got := SessionHome("", "", false, env); got != "" {
		t.Fatal("read was not opted in")
	}
	if got := SessionHome("", "", true, env); got != path {
		t.Fatalf("wrong home: %q", got)
	}
}
