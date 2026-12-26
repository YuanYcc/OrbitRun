package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Webhook limits enforced when settings are saved. The timeout and retry caps
// mirror the sender's own clamps in internal/notify so the UI reports a clear
// validation error instead of silently accepting a value that gets reduced.
const (
	maxWebhookHeaders        = 10
	maxWebhookHeaderNameLen  = 64
	maxWebhookHeaderValueLen = 512
	maxWebhookTimeoutSeconds = 15
	maxWebhookRetries        = 5
)

// sanitizeSMTPError classifies SMTP errors into user-friendly categories
// to prevent information leakage about internal system details
func sanitizeSMTPError(err error) string {
	if err == nil {
		return "SMTP test failed"
	}
	errStr := strings.ToLower(err.Error())

	// Classify errors by type
	switch {
	case strings.Contains(errStr, "select none to allow unencrypted smtp authentication") ||
		strings.Contains(errStr, "server does not offer tls"):
		return "Server requires plaintext SMTP auth. Choose None only if you trust the server and network."
	case strings.Contains(errStr, "authentication") || strings.Contains(errStr, "auth") ||
		strings.Contains(errStr, "username") || strings.Contains(errStr, "password") ||
		strings.Contains(errStr, "535") || strings.Contains(errStr, "530"):
		return "Authentication failed: check username/password"
	case strings.Contains(errStr, "connection") || strings.Contains(errStr, "refused") ||
		strings.Contains(errStr, "timeout") || strings.Contains(errStr, "no such host") ||
		strings.Contains(errStr, "i/o timeout"):
		return "Connection failed: unable to reach SMTP server"
	case strings.Contains(errStr, "tls") || strings.Contains(errStr, "ssl") ||
		strings.Contains(errStr, "certificate") || strings.Contains(errStr, "x509"):
		return "TLS error: try STARTTLS on port 587 or SSL/TLS on port 465"
	default:
		return "SMTP test failed"
	}
}

// SMTPTest sends a test email via the configured SMTP settings.
func (h *Handler) SMTPTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Rate limit: 30 second cooldown
	h.smtpTestMu.Lock()
	elapsed := time.Since(h.smtpTestLastSent)
	if elapsed < 30*time.Second {
		h.smtpTestMu.Unlock()
		remaining := int((30*time.Second - elapsed).Seconds())
		respondError(w, http.StatusTooManyRequests, fmt.Sprintf("please wait %d seconds before sending another test", remaining))
		return
	}
	h.smtpTestLastSent = time.Now()
	h.smtpTestMu.Unlock()

	if h.notifier == nil {
		respondError(w, http.StatusServiceUnavailable, "notification engine not configured")
		return
	}

	diag, err := h.notifier.TestSMTPDiag()
	if err != nil {
		h.logger.Error("SMTP test failed", "error", err)
		errorMsg := sanitizeSMTPError(err)
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"success":     false,
			"message":     errorMsg,
			"diagnostics": diag,
		})
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success":     true,
		"message":     "Test email sent successfully",
		"diagnostics": diag,
	})
}

// WebhookTest posts a test payload to the configured webhook endpoint.
func (h *Handler) WebhookTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Rate limit: 10 second cooldown
	h.webhookTestMu.Lock()
	elapsed := time.Since(h.webhookTestLastSent)
	if elapsed < 10*time.Second {
		h.webhookTestMu.Unlock()
		remaining := int((10*time.Second - elapsed).Seconds())
		respondError(w, http.StatusTooManyRequests, fmt.Sprintf("please wait %d seconds before sending another test", remaining))
		return
	}
	h.webhookTestLastSent = time.Now()
	h.webhookTestMu.Unlock()

	if h.notifier == nil {
		respondError(w, http.StatusServiceUnavailable, "notification engine not configured")
		return
	}

	if err := h.notifier.SendTestWebhook(); err != nil {
		h.logger.Error("webhook test failed", "error", err)
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Test webhook delivered successfully",
	})
}

// validateWebhookHeaders rejects malformed or oversized custom header sets at
// save time. net/http refuses non-token header names and control characters in
// values when the request is built, so anything accepted here that it would
// reject later would fail every delivery instead of failing the save.
func validateWebhookHeaders(headers map[string]string) error {
	if len(headers) > maxWebhookHeaders {
		return fmt.Errorf("at most %d custom headers are supported", maxWebhookHeaders)
	}
	for name, value := range headers {
		if name == "" {
			return fmt.Errorf("custom header names cannot be empty")
		}
		if len(name) > maxWebhookHeaderNameLen || len(value) > maxWebhookHeaderValueLen {
			return fmt.Errorf("custom header %q is too long", name)
		}
		if !isHeaderToken(name) {
			return fmt.Errorf("custom header name %q may only contain letters, digits, and !#$%%&'*+-.^_`|~", name)
		}
		if !isHeaderValue(value) {
			return fmt.Errorf("custom header %q contains invalid characters", name)
		}
	}
	return nil
}

// isHeaderToken reports whether s is an RFC 7230 token (a valid header name).
func isHeaderToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// isHeaderValue reports whether s contains only characters net/http accepts in
// a header value: printable ASCII, horizontal tab, and bytes above 0x7F.
func isHeaderValue(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\t' || (c >= 0x20 && c != 0x7f) {
			continue
		}
		return false
	}
	return true
}

// PushVAPIDKey returns the VAPID public key for push subscription.
func (h *Handler) PushVAPIDKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.notifier == nil {
		respondError(w, http.StatusServiceUnavailable, "notification engine not configured")
		return
	}
	key := h.notifier.GetVAPIDPublicKey()
	if key == "" {
		respondError(w, http.StatusServiceUnavailable, "push notifications not configured")
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"public_key": key})
}

// PushSubscribe handles POST (subscribe) and DELETE (unsubscribe) for push notifications.
func (h *Handler) PushSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		// Limit request body size to 64KB
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

		var body struct {
			Endpoint string `json:"endpoint"`
			Keys     struct {
				P256dh string `json:"p256dh"`
				Auth   string `json:"auth"`
			} `json:"keys"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			if err.Error() == "http: request body too large" {
				respondError(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			respondError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if body.Endpoint == "" || body.Keys.P256dh == "" || body.Keys.Auth == "" {
			respondError(w, http.StatusBadRequest, "endpoint, p256dh, and auth are required")
			return
		}
		if err := h.store.SavePushSubscription(body.Endpoint, body.Keys.P256dh, body.Keys.Auth); err != nil {
			h.logger.Error("failed to save push subscription", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save subscription")
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "subscribed"})
		return
	}

	if r.Method == http.MethodDelete {
		// Limit request body size to 64KB
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

		var body struct {
			Endpoint string `json:"endpoint"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			if err.Error() == "http: request body too large" {
				respondError(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			respondError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if body.Endpoint == "" {
			respondError(w, http.StatusBadRequest, "endpoint is required")
			return
		}
		if err := h.store.DeletePushSubscription(body.Endpoint); err != nil {
			h.logger.Error("failed to delete push subscription", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to delete subscription")
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "unsubscribed"})
		return
	}

	respondError(w, http.StatusMethodNotAllowed, "method not allowed")
}

// PushTest sends a test push notification to all subscribed devices.
func (h *Handler) PushTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Rate limit: 30 second cooldown
	h.pushTestMu.Lock()
	elapsed := time.Since(h.pushTestLastSent)
	if elapsed < 30*time.Second {
		h.pushTestMu.Unlock()
		remaining := int((30*time.Second - elapsed).Seconds())
		respondError(w, http.StatusTooManyRequests, fmt.Sprintf("please wait %d seconds before sending another test", remaining))
		return
	}
	h.pushTestLastSent = time.Now()
	h.pushTestMu.Unlock()

	if h.notifier == nil {
		respondError(w, http.StatusServiceUnavailable, "notification engine not configured")
		return
	}

	if err := h.notifier.SendTestPush(); err != nil {
		h.logger.Error("push test failed", "error", err)
		// Return generic error message to prevent information leakage
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"success": false,
			"message": "Push test failed",
		})
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Test push notification sent",
	})
}

// SystemAlerts returns active system alerts for the notification center.
func (h *Handler) SystemAlerts(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"alerts": []interface{}{}})
		return
	}

	alerts, err := h.store.GetActiveSystemAlerts()
	if err != nil {
		h.logger.Error("failed to get system alerts", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to get alerts")
		return
	}

	// Convert to JSON-friendly format
	result := make([]map[string]interface{}, 0, len(alerts))
	for _, alert := range alerts {
		result = append(result, map[string]interface{}{
			"id":        alert.ID,
			"type":      alert.AlertType,
			"severity":  alert.Severity,
			"title":     alert.Title,
			"message":   alert.Message,
			"provider":  alert.Provider,
			"createdAt": alert.CreatedAt.Format(time.RFC3339),
		})
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{"alerts": result})
}

// DismissAlert dismisses a single system alert.
func (h *Handler) DismissAlert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := h.store.DismissSystemAlert(req.ID); err != nil {
		h.logger.Error("failed to dismiss alert", "id", req.ID, "error", err)
		respondError(w, http.StatusInternalServerError, "failed to dismiss alert")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

// DismissAllAlerts dismisses all active system alerts.
func (h *Handler) DismissAllAlerts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	if err := h.store.DismissAllSystemAlerts(); err != nil {
		h.logger.Error("failed to dismiss all alerts", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to dismiss alerts")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

// SimulateAlert creates a test alert for UI verification.
func (h *Handler) SimulateAlert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	var req struct {
		Type     string `json:"type"`
		Severity string `json:"severity"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		Provider string `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Default values for simulation
	if req.Type == "" {
		req.Type = "test_alert"
	}
	if req.Severity == "" {
		req.Severity = "warning"
	}
	if req.Title == "" {
		req.Title = "Test Notification"
	}
	if req.Message == "" {
		req.Message = "This is a test notification to verify the notification center UI."
	}
	if req.Provider == "" {
		req.Provider = "system"
	}

	id, err := h.store.CreateSystemAlert(req.Provider, req.Type, req.Title, req.Message, req.Severity, "")
	if err != nil {
		h.logger.Error("failed to create simulated alert", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to create alert")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"id":       id,
		"type":     req.Type,
		"severity": req.Severity,
		"title":    req.Title,
		"message":  req.Message,
		"provider": req.Provider,
	})
}
