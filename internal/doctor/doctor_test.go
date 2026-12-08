package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReportsSecretNamesWithoutValues(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	content := "DEEPSEEK_API_KEY=sk-this-must-not-appear\nONWATCH_PORT=9211\n# comment\n"
	if err := os.WriteFile(envFile, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONWATCH_ADMIN_PASS", "changeme")
	report, err := Check(filepath.Join(dir, "data"), envFile)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Ready || !report.DataDirWritable {
		t.Fatalf("report %+v", report)
	}
	if !report.DefaultPassword {
		t.Fatal("default password was not flagged")
	}
	text := Format(report)
	if strings.Contains(text, "sk-this-must-not-appear") {
		t.Fatalf("report leaked a secret:\n%s", text)
	}
	if !strings.Contains(text, "DEEPSEEK_API_KEY") {
		t.Fatalf("secret name missing:\n%s", text)
	}
	if report.VaultBackend != "not-created" {
		t.Fatalf("vault %s", report.VaultBackend)
	}
}
