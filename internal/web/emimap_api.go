// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/queue"
)

const (
	emimapBase        = "/_orbitrun/emimap/v1/"
	emimapQueue       = emimapBase + "queue?view=summary"
	emimapSkew        = 30
	emimapReplayLimit = 4096
)

// This sits inside desktopHandler's exact Host check, outside the dashboard
// mux. A link signature is never accepted as a normal session or forwarded to
// a general-purpose endpoint. Match the raw query as well as the path.
func (link *desktopEMIMAP) wrap(next http.Handler, h *Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/_orbitrun/emimap/") {
			if strings.HasPrefix(r.Header.Get("Authorization"), "EMIMAP ") {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !isLoopbackRequest(r) || len(r.Header.Values("Origin")) != 0 {
			respondError(w, 403, "local_app_required")
			return
		}
		var serve http.HandlerFunc
		switch r.RequestURI {
		case emimapBase + "health":
			serve = h.Health
		case emimapBase + "agents?view=summary":
			serve = h.emimapAgents
		case emimapBase + "quota?provider=codex&quota=five_hour":
			serve = h.emimapQuota
		case emimapQueue:
			serve = h.QueueBoard
		default:
			http.NotFound(w, r)
			return
		}
		post := r.Method == http.MethodPost && r.RequestURI == emimapQueue
		if !post && r.Method != http.MethodGet {
			w.WriteHeader(405)
			return
		}
		keys := r.Header.Values("Idempotency-Key")
		if (post && (len(keys) != 1 || len(keys[0]) != 36 || !emimapJSON(r))) || (!post && len(keys) > 0) {
			respondError(w, 400, "invalid_request")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
		if err != nil || (!post && len(body) > 0) {
			respondError(w, 400, "invalid_body")
			return
		}
		// Read the bounded body before acquiring a lease. A partial upload
		// cannot delay revocation. A completed revoke fences in-flight writes.
		link.mu.RLock()
		defer link.mu.RUnlock()
		if !link.authenticate(w, r, body) {
			return
		}
		if post {
			if !emimapManual(body) {
				respondError(w, 400, "manual_reservation_required")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		serve(w, r)
	})
}

func emimapMAC(key []byte, text string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(text))
	return hex.EncodeToString(mac.Sum(nil))
}

func emimapNonce(nonce string) bool {
	if len(nonce) != 32 || strings.ToLower(nonce) != nonce {
		return false
	}
	_, err := hex.DecodeString(nonce)
	return err == nil
}

func (link *desktopEMIMAP) authenticate(w http.ResponseWriter, r *http.Request, body []byte) bool {
	stamp := r.Header.Get("X-EMIMAP-Time")
	nonce := r.Header.Get("X-EMIMAP-Nonce")
	auth := r.Header.Get("Authorization")
	now := time.Now().Unix()
	at, err := strconv.ParseInt(stamp, 10, 64)
	if len(link.key) != 32 || err != nil || stamp != strconv.FormatInt(at, 10) || at < now-emimapSkew || at > now+emimapSkew ||
		!emimapNonce(nonce) ||
		len(r.Header.Values("X-EMIMAP-Time")) != 1 || len(r.Header.Values("X-EMIMAP-Nonce")) != 1 ||
		len(r.Header.Values("Authorization")) != 1 {
		respondError(w, 401, "authorization_required")
		return false
	}
	digest := sha256.Sum256(body)
	signed := strings.Join([]string{r.Method, r.RequestURI, stamp, nonce, r.Header.Get("Idempotency-Key"), hex.EncodeToString(digest[:])}, "\n")
	if !hmac.Equal([]byte(auth), []byte("EMIMAP "+emimapMAC(link.key, signed))) {
		respondError(w, 401, "authorization_required")
		return false
	}
	if !link.acceptNonce(nonce, now, at+emimapSkew) {
		respondError(w, 403, "fresh_nonce_required")
		return false
	}
	// Lets the client verify a live listener before sending a project label.
	w.Header().Set("X-EMIMAP-Proof", emimapMAC(link.key, "orbitrun-v1\n"+nonce))
	return true
}

func (link *desktopEMIMAP) acceptNonce(nonce string, now, until int64) bool {
	link.replayMu.Lock()
	defer link.replayMu.Unlock()
	if expiry, ok := link.seen[nonce]; ok && expiry >= now {
		return false
	}
	if len(link.seen) >= emimapReplayLimit {
		// Never evict a still-valid nonce, even during a traffic spike.
		for n, expiry := range link.seen {
			if expiry < now {
				delete(link.seen, n)
			}
		}
		if len(link.seen) >= emimapReplayLimit {
			return false
		}
	}
	link.seen[nonce] = until
	return true
}

// Decode one flat object. Go's ordinary struct decoder accepts duplicate keys,
// case variants and nulls. These are ambiguous for consent and reservations.
// Remaining map entries identify any fields omitted by the caller.
func emimapFields(input io.Reader, fields map[string]any) bool {
	decoder := json.NewDecoder(input)
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] == nil {
			return false
		}
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil || string(raw) == "null" || json.Unmarshal(raw, fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	end, err := decoder.Token()
	return err == nil && end == json.Delim('}') && decoder.Decode(new(any)) == io.EOF
}

// The external reservation has fewer capabilities than the native queue API.
// In particular there is no task command, authorization flag or budget update.
func emimapManual(body []byte) bool {
	var req queueAddRequest
	fields := map[string]any{
		"project": &req.Project, "mode": &req.Mode, "priority": &req.Priority,
		"reserved": &req.Reserved, "min_remaining": &req.MinRemaining,
		"task_type": &req.TaskType, "resets_at": &req.ResetsAt,
	}
	if !utf8.Valid(body) || !emimapFields(bytes.NewReader(body), fields) {
		return false
	}
	// An absent reset is allowed. An explicitly empty timestamp is invalid.
	if fields["resets_at"] == nil && req.ResetsAt == "" {
		return false
	}
	delete(fields, "resets_at")
	if len(fields) != 0 || req.Mode != queue.ModeManual ||
		strings.TrimSpace(req.Project) == "" || utf8.RuneCountInString(req.Project) > 60 || labelForSummary(req.Project) != req.Project ||
		req.Priority < 1 || req.Priority > 5 || req.Reserved < 0 || req.Reserved > 1 || req.MinRemaining < 0.01 || req.MinRemaining > 1 {
		return false
	}
	switch req.TaskType {
	case "development", "review", "test", "docs", "operations":
		// The native handler validates the UUID, parses reset time, and owns
		// idempotent queue updates and receipt generation.
		return true
	}
	return false
}

// Restrict the monitor to stored quotas. Do not offer the wallet interface,
// probe the PATH or supply home directories, environment or DSH sessions.
type emimapReadings struct {
	reader     agents.StoreReader
	visibility map[string]map[string]bool
}

func (m emimapReadings) Window(provider string) (agents.Window, error) {
	if m.visibility[provider]["trashed"] {
		return agents.Window{}, nil
	}
	return m.reader.Window(provider)
}

func (m emimapReadings) NamedWindows(provider string, primary agents.Window, now time.Time) map[string]agents.Reading {
	return m.reader.NamedWindows(provider, primary, now)
}

func (h *Handler) emimapAgents(w http.ResponseWriter, r *http.Request) {
	source := emimapReadings{agents.StoreReader{DB: h.store, Context: r.Context()}, h.providerVisibilityMap()}
	rows, err := agents.Monitor("", func(string) string { return "" }, nil, source, nil, time.Now().UTC())
	if err != nil {
		respondError(w, 500, "quota_monitor_failed")
		return
	}
	out := make([]agents.Row, 0, len(rows))
	for _, row := range rows {
		if source.visibility[row.Provider]["trashed"] {
			continue
		}
		// Provider-defined model IDs can include private free-form text.
		if row.QuotaWindow != "five_hour" && row.QuotaWindow != "seven_day" {
			row.QuotaWindow = ""
		}
		if row.Status == agents.StatusNotDetected {
			row.Status = agents.StatusNoSample
		}
		out = append(out, agents.Row{
			ID: row.ID, Name: row.Name, Provider: row.Provider, Status: row.Status, QuotaWindow: row.QuotaWindow,
			RemainingPercent: row.RemainingPercent, LastUpdated: row.LastUpdated, ResetsAt: row.ResetsAt,
			Windows: row.Windows, Samples: row.Samples, Verdict: row.Verdict,
		})
	}
	respondJSON(w, 200, map[string]any{"agents": out})
}

func (h *Handler) emimapQuota(w http.ResponseWriter, r *http.Request) {
	if h.providerVisibilityMap()["codex"]["trashed"] {
		respondJSON(w, 200, map[string]string{"provider": "codex", "quota": "five_hour", "verdict": "insufficient_data"})
		return
	}
	h.QuotaNow(w, r)
}
