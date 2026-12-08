package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/queue"
	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

// QueueBoard lists the reset-aware queue and accepts a new job or a project budget.
// It does not run commands. Auto mode still requires authorization, and this
// endpoint never sets that flag.
func (h *Handler) QueueBoard(w http.ResponseWriter, r *http.Request) {
	if !h.experimental() {
		http.NotFound(w, r)
		return
	}
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]any{"jobs": []any{}, "reason": "no local database"})
		return
	}
	path := queuePath(h.store.Path())
	switch r.Method {
	case http.MethodGet:
		h.writeQueue(w, path)
	case http.MethodPost:
		h.addQueue(w, r, path)
	default:
		respondError(w, http.StatusMethodNotAllowed, "GET or POST")
	}
}

func queuePath(dbPath string) string {
	if dbPath == "" || dbPath == ":memory:" {
		return ""
	}
	return filepath.Join(filepath.Dir(dbPath), "queue.json")
}

func (h *Handler) writeQueue(w http.ResponseWriter, path string) {
	if path == "" {
		respondJSON(w, http.StatusOK, map[string]any{"jobs": []any{}, "reason": "queue file is not available for this database"})
		return
	}
	f, err := queue.Load(path)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "queue file could not be read")
		return
	}
	forecast := h.queueForecast()
	now := time.Now().UTC()
	for i := range f.Jobs {
		f.Jobs[i] = queue.Decide(f.Jobs[i], forecast, now)
	}
	limit := forecast.Limit
	if limit <= 0 {
		limit = 1
	}
	f.Jobs = queue.AllocateWithBudgets(f.Jobs, limit, budgetMap(f.Budgets))
	respondJSON(w, http.StatusOK, map[string]any{
		"jobs":      f.Jobs,
		"budgets":   f.Budgets,
		"limit":     limit,
		"verdict":   forecast.Verdict,
		"reason":    forecast.Reason,
		"resets_at": forecastReset(f),
	})
}

func forecastReset(f queue.File) string {
	for _, job := range f.Jobs {
		if !job.ResetsAt.IsZero() {
			return job.ResetsAt.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func budgetMap(budgets []queue.ProjectBudget) map[string]float64 {
	if len(budgets) == 0 {
		return nil
	}
	out := make(map[string]float64, len(budgets))
	for _, b := range budgets {
		out[b.Project] = b.Reserved
	}
	return out
}

func (h *Handler) queueForecast() sounding.Result {
	points, err := h.store.QuotaHistory("codex", "five_hour", -1, 50)
	if err != nil || len(points) == 0 {
		names, nerr := h.store.QuotaNames("codex")
		if nerr != nil || len(names) == 0 {
			return sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "no local samples", Limit: 1, RemainingNow: 1}
		}
		points, err = h.store.QuotaHistory("codex", names[0], -1, 50)
		if err != nil || len(points) == 0 {
			return sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "no local samples", Limit: 1, RemainingNow: 1}
		}
	}
	last := points[len(points)-1]
	limit := 1.0
	if last.Utilization > 1.5 {
		limit = 100
	}
	remaining := limit - last.Utilization
	if remaining < 0 {
		remaining = 0
	}
	if !last.ResetKnown {
		return sounding.Result{Verdict: sounding.VerdictUnknownReset, Reason: "the provider sample has no reset time", Limit: limit, RemainingNow: remaining}
	}
	samples := make([]sounding.Sample, len(points))
	for i, p := range points {
		samples[i] = sounding.Sample{At: p.At, Used: p.Utilization, Limit: limit}
	}
	return sounding.Fit(samples, 0, time.Now().UTC(), last.ResetsAt)
}

type queueAddRequest struct {
	Project      string  `json:"project"`
	Priority     int     `json:"priority"`
	Reserved     float64 `json:"reserved"`
	MinRemaining float64 `json:"min_remaining"`
	TaskCost     float64 `json:"task_cost"`
	Mode         string  `json:"mode"`
	TaskType     string  `json:"task_type"`
	ResetsAt     string  `json:"resets_at"`
	Budget       float64 `json:"budget"`
}

func (h *Handler) addQueue(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" {
		respondError(w, http.StatusBadRequest, "queue file is not available for this database")
		return
	}
	var req queueAddRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid queue request")
		return
	}
	req.Project = strings.TrimSpace(req.Project)
	if req.Project == "" {
		respondError(w, http.StatusBadRequest, "project is required")
		return
	}
	if req.Reserved < 0 || req.TaskCost < 0 || req.Budget < 0 || req.MinRemaining < 0 || req.MinRemaining > 1 || req.Budget > 1 || req.Reserved > 1 {
		respondError(w, http.StatusBadRequest, "reserved, budget, and min_remaining are fractions from 0 to 1")
		return
	}
	f, err := queue.Load(path)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "queue file could not be read")
		return
	}
	if req.Budget > 0 {
		replaced := false
		for i := range f.Budgets {
			if f.Budgets[i].Project == req.Project {
				f.Budgets[i].Reserved = req.Budget
				replaced = true
			}
		}
		if !replaced {
			f.Budgets = append(f.Budgets, queue.ProjectBudget{Project: req.Project, Reserved: req.Budget})
		}
	}
	if req.Mode != "" || req.Reserved > 0 || req.TaskCost > 0 || req.Priority != 0 || req.ResetsAt != "" {
		if req.Mode == "" {
			req.Mode = queue.ModeManual
		}
		if req.Mode != queue.ModeManual && req.Mode != queue.ModeRecommended && req.Mode != queue.ModeAuto {
			respondError(w, http.StatusBadRequest, "mode must be manual, recommended, or auto")
			return
		}
		var reset time.Time
		if req.ResetsAt != "" {
			reset, err = time.Parse(time.RFC3339, req.ResetsAt)
			if err != nil {
				respondError(w, http.StatusBadRequest, "resets_at must be RFC3339")
				return
			}
		}
		if req.MinRemaining == 0 {
			req.MinRemaining = 0.95
		}
		f.Jobs = append(f.Jobs, queue.Job{
			ID:           fmt.Sprintf("job-%d", len(f.Jobs)+1),
			Project:      req.Project,
			TaskType:     req.TaskType,
			Mode:         req.Mode,
			Priority:     req.Priority,
			Reserved:     req.Reserved,
			MinRemaining: req.MinRemaining,
			TaskCost:     req.TaskCost,
			ResetsAt:     reset,
			Status:       queue.StatusWaiting,
		})
	}
	if err := queue.Save(path, f); err != nil {
		respondError(w, http.StatusInternalServerError, "queue file could not be saved")
		return
	}
	h.writeQueue(w, path)
}

// SetupStatus tells the dashboard whether the first-run guide is still open.
func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	if !h.experimental() {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	done := ""
	if h.store != nil {
		done, _ = h.store.GetSetting("setup_complete")
	}
	host, port, poll := "", 0, 120
	if h.config != nil {
		host = h.config.Host
		port = h.config.Port
		if h.config.PollInterval > 0 {
			poll = int(h.config.PollInterval.Seconds())
		}
	}
	respondJSON(w, http.StatusOK, map[string]any{
		"needs_setup":      done != "done",
		"default_password": h.config != nil && h.config.IsDefaultPassword(),
		"host":             host,
		"port":             port,
		"poll_interval":    poll,
		"env_path":         envPathForDB(h.storePath()),
		"note":             "API keys stay in Settings → Providers or in each tool's own login. This guide writes only the bind address, port, and poll interval.",
	})
}

// SetupApply writes the non-secret runtime keys and, when asked, the dashboard password.
// Host, port, and poll interval take effect on the next start.
func (h *Handler) SetupApply(w http.ResponseWriter, r *http.Request) {
	if !h.experimental() {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		Host            string `json:"host"`
		Port            int    `json:"port"`
		PollInterval    int    `json:"poll_interval"`
		Skip            bool   `json:"skip"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid setup request")
		return
	}
	if req.Skip {
		if h.store != nil {
			_ = h.store.SetSetting("setup_complete", "done")
		}
		respondJSON(w, http.StatusOK, map[string]any{"done": true, "skipped": true})
		return
	}
	updates := map[string]string{}
	if req.Host != "" {
		if !allowedBindHost(req.Host) {
			respondError(w, http.StatusBadRequest, "host must be 127.0.0.1, localhost, or an IP address")
			return
		}
		updates["ONWATCH_HOST"] = req.Host
	}
	if req.Port != 0 {
		if req.Port < 1 || req.Port > 65535 {
			respondError(w, http.StatusBadRequest, "port must be from 1 to 65535")
			return
		}
		updates["ONWATCH_PORT"] = strconv.Itoa(req.Port)
	}
	if req.PollInterval != 0 {
		if req.PollInterval < 10 || req.PollInterval > 3600 {
			respondError(w, http.StatusBadRequest, "poll interval must be from 10 to 3600 seconds")
			return
		}
		updates["ONWATCH_POLL_INTERVAL"] = strconv.Itoa(req.PollInterval)
	}
	envPath := envPathForDB(h.storePath())
	if len(updates) > 0 {
		if envPath == "" {
			respondError(w, http.StatusBadRequest, "no .env location for this database")
			return
		}
		if err := updateEnvKeys(envPath, updates); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.NewPassword != "" {
		if h.sessions == nil || h.store == nil {
			respondError(w, http.StatusBadRequest, "password change is not available")
			return
		}
		if len(req.NewPassword) < 6 {
			respondError(w, http.StatusBadRequest, "new password must be at least 6 characters")
			return
		}
		h.sessions.mu.RLock()
		stored := h.sessions.passwordHash
		h.sessions.mu.RUnlock()
		if !h.sessions.passwordMatches(req.CurrentPassword, stored) {
			respondError(w, http.StatusUnauthorized, "current password is incorrect")
			return
		}
		hashed, err := HashPassword(req.NewPassword)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "failed to process new password")
			return
		}
		if err := h.store.UpsertUser(h.sessions.username, hashed); err != nil {
			respondError(w, http.StatusInternalServerError, "failed to save new password")
			return
		}
		h.sessions.UpdatePassword(hashed)
	}
	if h.store != nil {
		_ = h.store.SetSetting("setup_complete", "done")
	}
	respondJSON(w, http.StatusOK, map[string]any{
		"done":     true,
		"env_path": envPath,
		"note":     "Bind address, port, and poll interval apply the next time onWatch starts. The new password is in effect now.",
	})
}

func (h *Handler) storePath() string {
	if h.store == nil {
		return ""
	}
	return h.store.Path()
}

func envPathForDB(dbPath string) string {
	if dbPath == "" || dbPath == ":memory:" {
		return ""
	}
	dir := filepath.Dir(dbPath)
	if filepath.Base(dir) == "data" {
		return filepath.Join(filepath.Dir(dir), ".env")
	}
	return filepath.Join(dir, ".env")
}

func allowedBindHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, " \t\r\n") {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" {
		return true
	}
	for _, c := range host {
		if (c < '0' || c > '9') && c != '.' && c != ':' && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return strings.Contains(host, ".") || strings.Contains(host, ":")
}

// setupEnvKeys are the only keys the guide may write. Secrets stay out of this path.
var setupEnvKeys = map[string]struct{}{
	"ONWATCH_HOST":          {},
	"ONWATCH_PORT":          {},
	"ONWATCH_POLL_INTERVAL": {},
}

func updateEnvKeys(path string, updates map[string]string) error {
	for key, value := range updates {
		if _, ok := setupEnvKeys[key]; !ok {
			return fmt.Errorf("refusing to write %s", key)
		}
		if strings.ContainsAny(value, "\r\n") || strings.TrimSpace(value) == "" {
			return fmt.Errorf("refusing empty or multi-line value for %s", key)
		}
	}
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(string(existing), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(trimmed, "=")
		k = strings.TrimSpace(k)
		if !ok {
			continue
		}
		if value, repl := updates[k]; repl {
			lines[i] = k + "=" + value
			seen[k] = true
		}
	}
	var extra []string
	for key, value := range updates {
		if !seen[key] {
			extra = append(extra, key+"="+value)
		}
	}
	body := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if len(extra) > 0 {
		if body != "" {
			body += "\n"
		}
		body += strings.Join(extra, "\n")
	}
	body += "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o600)
}
