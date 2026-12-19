// Package handoff writes a local package another agent can pick up. The
// package carries a task, an optional budget forecast, and files the user
// named. It refuses to write anything when the task or a file contains a
// secret-shaped value, and the error does not echo that value.
package handoff

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const Format = "soundingline.handoff"

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9\-._~+/]{12,}=*`),
	regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{16,}`),
	regexp.MustCompile(`xai-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`(?i)(api[_-]?key|secret|access[_-]?token|refresh[_-]?token|password)\s*[:=]\s*['\"]?[A-Za-z0-9_\-.]{12,}`),
	regexp.MustCompile(`(?i)(?:cookie|set-cookie)\s*[:=]\s*\S{16,}`),
	regexp.MustCompile(`(?i)(?:session|sessionid|sid|auth_token)\s*=\s*[A-Za-z0-9+/=._\-]{16,}`),
}

var highEntropyToken = regexp.MustCompile(`[A-Za-z0-9+/=_\-]{24,}`)

// Budget is the forecast section. Status "unknown" is the honest empty state.
type Budget struct {
	Status string          `json:"status"`
	Reason string          `json:"reason,omitempty"`
	Raw    json.RawMessage `json:"forecast,omitempty"`
}

// Request is one export.
type Request struct {
	Task      string
	Budget    *Budget
	Files     []string
	OutputDir string
	Now       time.Time
}

type fileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type manifest struct {
	Format    string      `json:"format"`
	Version   int         `json:"version"`
	CreatedAt string      `json:"created_at"`
	Producer  string      `json:"producer"`
	TaskFile  string      `json:"task_file"`
	Budget    string      `json:"budget_file"`
	Files     []fileEntry `json:"files"`
	Note      string      `json:"note"`
}

// Export writes the package. On a secret finding it removes the output
// directory it created and returns an error that names the file only.
func Export(req Request) error {
	if strings.TrimSpace(req.Task) == "" {
		return errors.New("handoff: task is empty")
	}
	if req.OutputDir == "" {
		return errors.New("handoff: output directory is required")
	}
	if len(req.Task) > maxTask {
		return errors.New("handoff: task is over 64 KiB")
	}
	if containsSecret(req.Task) {
		return errors.New("handoff: task text contains a secret-shaped value and was not written")
	}
	now := req.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := os.MkdirAll(filepath.Dir(req.OutputDir), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(req.OutputDir, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("handoff: choose a new output directory; the existing directory was not changed")
		}
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(req.OutputDir)
		}
	}()

	budget := req.Budget
	if budget == nil {
		budget = &Budget{Status: "unknown", Reason: "no local forecast was attached"}
	}
	if budget.Status == "" {
		budget.Status = "unknown"
	}
	budgetJSON, err := json.Marshal(budget)
	if err != nil {
		return fmt.Errorf("handoff: invalid budget: %w", err)
	}
	if containsSecret(string(budgetJSON)) {
		return errors.New("handoff: budget contains a secret-shaped value and was not written")
	}
	budgetPath := filepath.Join(req.OutputDir, "budget.json")
	if err := writeJSON(budgetPath, budget); err != nil {
		return err
	}
	taskPath := filepath.Join(req.OutputDir, "task.md")
	if err := os.WriteFile(taskPath, []byte(req.Task), 0600); err != nil {
		return err
	}

	var files []fileEntry
	for _, src := range req.Files {
		entry, err := copyFile(req.OutputDir, src)
		if err != nil {
			return err
		}
		files = append(files, entry)
	}
	man := manifest{
		Format:    Format,
		Version:   1,
		CreatedAt: now.UTC().Format(time.RFC3339),
		Producer:  "soundingline",
		TaskFile:  "task.md",
		Budget:    "budget.json",
		Files:     files,
		Note:      "Local handoff package. It must not contain credentials. The receiver has to re-check.",
	}
	if err := writeJSON(filepath.Join(req.OutputDir, "manifest.json"), man); err != nil {
		return err
	}
	if err := Verify(req.OutputDir); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Verify validates the package against its manifest. Hashes detect corruption;
// they do not authenticate the producer.
func Verify(dir string) error {
	_, _, err := readVerified(dir)
	return err
}

const maxPackageFile = 8 << 20
const maxTask = 64 << 10

func readVerified(dir string) (manifest, []byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return manifest{}, nil, err
	}
	defer root.Close()
	var man manifest
	failed := func(err error) (manifest, []byte, error) { return manifest{}, nil, err }
	raw, err := readPackageFile(root, "manifest.json", maxTask)
	if err != nil {
		return failed(err)
	}
	if err := json.Unmarshal(raw, &man); err != nil {
		return failed(errors.New("handoff: manifest is not valid json"))
	}
	if man.Format != Format || man.Version != 1 || man.TaskFile != "task.md" || man.Budget != "budget.json" {
		return failed(errors.New("handoff: unsupported manifest format or file layout"))
	}
	task, err := readPackageFile(root, "task.md", maxTask)
	if err != nil {
		return failed(err)
	}
	if _, err := readPackageFile(root, "budget.json", maxPackageFile); err != nil {
		return failed(err)
	}
	seen := make(map[string]bool)
	if len(man.Files) > 0 {
		info, err := root.Lstat("context")
		if err != nil || !info.IsDir() {
			return failed(errors.New("handoff: context must be an actual directory"))
		}
	}
	for _, f := range man.Files {
		name, ok := strings.CutPrefix(f.Path, "context/")
		if !ok || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:\r\n") || seen[f.Path] {
			return failed(errors.New("handoff: invalid or duplicate attachment path"))
		}
		seen[f.Path] = true
		data, err := readPackageFile(root, f.Path, maxPackageFile)
		if err != nil {
			return failed(err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(data)) != f.Bytes {
			return failed(fmt.Errorf("handoff: %s does not match the manifest", f.Path))
		}
	}
	return man, task, nil
}

func readPackageFile(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("handoff: %s must be a regular file within its size limit", filepath.Base(name))
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("handoff: package exceeds the file size limit")
	}
	if containsSecret(string(data)) {
		return nil, fmt.Errorf("handoff: %s contains a secret-shaped value", filepath.Base(name))
	}
	return data, nil
}

func copyFile(root, src string) (fileEntry, error) {
	if secretPattern(src) {
		return fileEntry{}, errors.New("handoff: a file path contains a secret-shaped value and was not copied")
	}
	info, err := os.Stat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPackageFile {
		return fileEntry{}, errors.New("handoff: attachment must be a regular file no larger than 8 MiB")
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fileEntry{}, err
	}
	if containsSecret(string(data)) {
		return fileEntry{}, fmt.Errorf("handoff: %s contains a secret-shaped value and was not copied", filepath.Base(src))
	}
	rel := filepath.ToSlash(filepath.Join("context", filepath.Base(src)))
	dest := filepath.Join(root, filepath.FromSlash(rel))
	if strings.ContainsAny(filepath.Base(src), "\\:\r\n") {
		return fileEntry{}, errors.New("handoff: unsupported attachment name")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return fileEntry{}, err
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fileEntry{}, err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return fileEntry{}, err
	}
	if closeErr != nil {
		return fileEntry{}, closeErr
	}
	sum := sha256.Sum256(data)
	return fileEntry{Path: rel, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(data))}, nil
}

func secretPattern(s string) bool {
	for _, p := range secretPatterns {
		if p.MatchString(s) {
			return true
		}
	}
	return false
}

func containsSecret(s string) bool {
	if secretPattern(s) {
		return true
	}
	for _, token := range highEntropyToken.FindAllString(s, -1) {
		if highEntropy(token) {
			return true
		}
	}
	return false
}

// highEntropy reports a token that looks like a credential rather than a git
// hash or a hex digest sitting on its own. Pure hex of length 40 or 64 is
// left alone. Mixed-class strings of 24 or more characters with at least
// 3.5 bits per character are treated as secrets.
func highEntropy(token string) bool {
	if len(token) < 24 {
		return false
	}
	hexOnly := true
	var lower, upper, digit, other int
	freq := map[rune]int{}
	for _, r := range token {
		freq[r]++
		switch {
		case r >= '0' && r <= '9':
			digit++
		case r >= 'a' && r <= 'f':
			lower++
		case r >= 'g' && r <= 'z':
			lower++
			hexOnly = false
		case r >= 'A' && r <= 'F':
			upper++
		case r >= 'G' && r <= 'Z':
			upper++
			hexOnly = false
		default:
			other++
			hexOnly = false
		}
	}
	if hexOnly && (len(token) == 40 || len(token) == 64) {
		return false
	}
	classes := 0
	for _, n := range []int{lower, upper, digit, other} {
		if n > 0 {
			classes++
		}
	}
	if classes < 3 {
		return false
	}
	var entropy float64
	n := float64(len(token))
	for _, count := range freq {
		p := float64(count) / n
		entropy -= p * math.Log2(p)
	}
	return entropy >= 3.5
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0600)
}
