// SPDX-License-Identifier: AGPL-3.0-only
package agents

import "strings"

// Pure Windows path matching is independently testable on the Linux build host.
// App Paths is a filename. PATH and package manager hints are directories.
type winCodexHint struct {
	source, path string
	file         bool
}

func matchWinCodex(hints []winCodexHint, regular func(string) bool) string {
	seen := map[string]bool{}
	match := func(p string) bool {
		k := strings.ToLower(p)
		if seen[k] {
			return false
		}
		seen[k] = true
		if !regular(p) {
			return false
		}
		// Electron app bundles also use Codex.exe. A GUI bundle entry is not CLI.
		dir := p[:strings.LastIndex(p, `\`)+1]
		return !(strings.HasSuffix(k, ".exe") && regular(dir+`resources\app.asar`))
	}
	for _, h := range hints {
		p := strings.TrimSpace(h.path)
		if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
			p = p[1 : len(p)-1]
		}
		p = strings.ReplaceAll(p, "/", `\`)
		if len(p) < 3 || !((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) || p[1:3] != `:\` || strings.ContainsAny(p[3:], `:"*?<>|`+"\x00\r\n") {
			continue
		}
		valid := true
		for _, component := range strings.Split(p[3:], `\`) {
			if component == ".." || component == "." {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		if h.file {
			name := p[strings.LastIndex(p, `\`)+1:]
			if strings.EqualFold(name, "codex.exe") && match(p) {
				return h.source
			}
		} else {
			dir := strings.TrimRight(p, `\`) + `\`
			for _, name := range []string{"codex.exe", "codex.cmd"} {
				if match(dir + name) {
					return h.source
				}
			}
		}
	}
	return ""
}

// Preserve the rest for Windows' own expansion. No user environment is mutated.
func expandCodexKnownFolders(s string, folders map[string]string) string {
	var b strings.Builder
	for len(s) > 0 {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		j := strings.IndexByte(s[1:], '%')
		if j < 0 {
			b.WriteString(s)
			break
		}
		end := j + 2
		key := strings.ToUpper(s[1 : end-1])
		if v := folders[key]; v != "" {
			b.WriteString(v)
		} else {
			b.WriteString(s[:end])
		}
		s = s[end:]
	}
	return b.String()
}

// Official standalone installer: https://releases.openai.com/codex/install.ps1
// Only its public-facing bin directory is needed. Do not traverse CODEX_HOME,
// enumerated package versions, credentials, saved sessions, or other user data.
func winCodexInstallDirs(getenv func(string) string, folders map[string]string) []winCodexHint {
	hints := []winCodexHint{{"standalone_override", getenv("CODEX_INSTALL_DIR"), false}, {"npm_prefix", getenv("NPM_CONFIG_PREFIX"), false}}
	for _, f := range []struct{ env, sub, src string }{
		{"LOCALAPPDATA", `Programs\OpenAI\Codex\bin`, "standalone_default"},
		{"APPDATA", "npm", "npm_default"}, {"LOCALAPPDATA", `Microsoft\WinGet\Links`, "winget_links"}, {"USERPROFILE", `.local\bin`, "user_bin"},
	} {
		for _, base := range []string{getenv(f.env), folders[f.env]} {
			if base != "" {
				hints = append(hints, winCodexHint{f.src, strings.TrimRight(base, `\/`) + `\` + f.sub, false})
			}
		}
	}
	return hints
}
