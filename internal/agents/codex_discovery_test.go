// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the Windows candidate matcher on every build OS, with different drive
// letters, redirected directories and no profile. No real registry or files.
func TestCodexWindowsRegisteredPaths(t *testing.T) {
	cases := []struct {
		name, source string
		inputs       []winCodexHint
		file         string
	}{
		{"USB installation on process PATH", "path", []winCodexHint{{"path", `I:\开发 软件\bin`, false}}, `I:\开发 软件\bin\codex.exe`},
		{"custom npm prefix cmd shim", "npm_prefix", []winCodexHint{{"npm_prefix", `R:\npm tools`, false}}, `R:\npm tools\codex.cmd`},
		{"App Paths per user explicit exe", "app_paths_user", []winCodexHint{{"app_paths_user", `"U:\custom path\CODEX.EXE"`, true}}, `U:\custom path\CODEX.EXE`},
		{"App Paths machine", "app_paths_machine", []winCodexHint{{"app_paths_machine", `K:\bin\codex.exe`, true}}, `K:\bin\codex.exe`},
		{"stale process PATH picks official persisted PATH", "machine_path", []winCodexHint{{"path", `D:\removed`, false}, {"machine_path", `F:\programs\nodejs`, false}}, `F:\programs\nodejs\codex.cmd`},
		{"reject registered other app", "", []winCodexHint{{"app_paths_user", `U:\not-codex.exe`, true}}, `U:\not-codex.exe`},
		{"reject profile paths", "", []winCodexHint{{"app_paths_user", `U:\.codex\auth.json`, true}}, `U:\.codex\auth.json`},
		{"reject UNC, drive-relative, current dir, ADS", "", []winCodexHint{{"path", `\\host\sh`, false}, {"path", `C:temp`, false}, {"path", ".", false}, {"app_paths_user", `C:\x:virtual\codex.exe`, true}}, ""},
		{"reject unregistered portable", "", []winCodexHint{{"path", `X:\registered`, false}}, `Y:\random\codex.exe`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := matchWinCodex(tc.inputs, func(path string) bool {
				if tc.file == "" {
					t.Fatalf("unexpected stat of %q", path)
				}
				return strings.EqualFold(tc.file, path)
			})
			if got != tc.source {
				t.Fatalf("got %q want %q", got, tc.source)
			}
		})
	}
}

func TestCodexInstallationAndQuotaIndependent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		binary  bool
		profile string
		data    bool
	}{
		{"isolated installed", true, "", false}, {"ordinary codex profile only", false, ".codex/auth.json", false}, {"legacy OpenCode evidence only", false, ".local/share/opencode/auth.json", false}, {"installed with profile", true, ".codex/auth.json", false}, {"stored quota without CLI", false, "", true}, {"nothing installed", false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.profile != "" {
				p := filepath.Join(home, tc.profile)
				if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("NOT EVEN JSON - do not open"), 0000); err != nil {
					t.Fatal(err)
				}
			}
			r := mapReader{}
			if tc.data {
				r["codex"] = Window{Points: []Point{{At: time.Now().Add(-time.Hour), Utilization: 13}}}
			}
			rows, err := Monitor(home, func(string) string { return "" }, func(name string) bool { return name == "codex" && tc.binary }, r, nil, time.Now())
			if err != nil || len(rows) != 10 {
				t.Fatal(err, len(rows))
			}
			for _, row := range rows {
				if row.ID != "codex" {
					if row.Installation != nil {
						t.Fatal("changed other agent")
					}
					continue
				}
				if row.Installation == nil || row.Installation.Detected != tc.binary || row.AccountStatus != "unverified" {
					t.Fatalf("incorrect installation or account state: %+v", row)
				}
				if tc.binary || tc.profile != "" {
					if row.Status != StatusNoSample {
						t.Fatalf("lost local evidence %+v", row)
					}
				} else if tc.data {
					if row.Status != StatusHistory {
						t.Fatal(row.Status)
					}
				} else if row.Status != StatusNotDetected {
					t.Fatal(row.Status)
				}
				if !tc.data && (row.RemainingPercent != nil || row.ResetsAt != "" || row.Samples != 0) {
					t.Fatal("fabricated quota")
				}
			}
		})
	}
}

func TestCodexWinRegisteredRelativeToOriginalKnownFolder(t *testing.T) {
	if got := expandCodexKnownFolders(`%UsErPrOfIlE%\other tools;%APPDATA%\npm;%ProgramFiles%\bin`, map[string]string{"USERPROFILE": `U:\people\test`, "APPDATA": `V:\redirected-roaming`}); got != `U:\people\test\other tools;V:\redirected-roaming\npm;%ProgramFiles%\bin` {
		t.Fatal(got)
	}
}
func TestCodexRejectElectronGUI(t *testing.T) {
	found := map[string]bool{`I:\apps\Codex.exe`: true, `I:\apps\resources\app.asar`: true}
	if src := matchWinCodex([]winCodexHint{{"app_paths_user", `I:\apps\Codex.exe`, true}}, func(p string) bool { return found[p] }); src != "" {
		t.Fatal("GUI-only app reported as CLI", src)
	}
}
func TestCodexScopedProfileIsNotInstalledOrConnected(t *testing.T) {
	home, scope := t.TempDir(), t.TempDir()
	if e := os.WriteFile(filepath.Join(scope, "auth.json"), []byte("fixture, not a credential"), 0000); e != nil {
		t.Fatal(e)
	}
	rows, _ := Monitor(home, func(key string) string {
		if key == "CODEX_HOME" {
			return scope
		}
		return ""
	}, nil, nil, nil, time.Now())
	for _, r := range rows {
		if r.ID == "codex" && (r.Installation.Detected || r.AccountStatus != "unverified" || r.Status != StatusNoSample || strings.Contains(r.Evidence, scope)) {
			t.Fatalf("incorrect scoped result: %+v", r)
		}
	}
}

func TestCodexOfficialStandaloneWithIsolatedProfile(t *testing.T) {
	vars := map[string]string{"USERPROFILE": `I:\trial\empty`, "LOCALAPPDATA": `I:\trial\temp`, "CODEX_INSTALL_DIR": `M:\dev\tools`}
	host := map[string]string{"LOCALAPPDATA": `T:\redirected app data`}
	hints := winCodexInstallDirs(func(key string) string { return vars[key] }, host)
	for p, want := range map[string]string{`M:\dev\tools\codex.exe`: "standalone_override", `T:\redirected app data\Programs\OpenAI\Codex\bin\codex.exe`: "standalone_default"} {
		if got := matchWinCodex(hints, func(s string) bool { return s == p }); got != want {
			t.Fatalf("%q: %s != %s", p, got, want)
		}
	}
	for _, h := range hints {
		if strings.Contains(strings.ToLower(h.path), `.codex`) {
			t.Fatal("installation attempted to use the host account profile")
		}
	}
}
