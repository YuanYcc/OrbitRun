package web

import (
	"encoding/json"
	"net/http"
	"time"
)

// Login error codes for whitelisting - prevents XSS and information leakage
const (
	LoginErrorInvalid   = "invalid"
	LoginErrorExpired   = "expired"
	LoginErrorRequired  = "required"
	LoginErrorRateLimit = "ratelimit"
)

// loginErrors maps whitelisted error codes to user-friendly messages
var loginErrors = map[string]string{
	LoginErrorInvalid:   "Invalid username or password",
	LoginErrorExpired:   "Session expired, please log in again",
	LoginErrorRequired:  "Authentication required",
	LoginErrorRateLimit: "Too many login attempts. Please try again later.",
}

// Login handles GET (show form) and POST (authenticate).
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	// If already logged in, redirect to dashboard
	bp := h.getBasePath()
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if h.sessions != nil && h.sessions.ValidateToken(cookie.Value) {
			http.Redirect(w, r, bp+"/", http.StatusFound)
			return
		}
	}

	if r.Method == http.MethodPost {
		h.loginPost(w, r)
		return
	}

	// Use whitelisted error messages to prevent XSS and info leakage
	errorCode := r.URL.Query().Get("error")
	errorMsg := loginErrors[errorCode] // empty string if not in whitelist

	data := map[string]interface{}{
		"Title":        "Login",
		"Error":        errorMsg,
		"Version":      h.version,
		"BasePath":     h.getBasePath(),
		"Experimental": h.experimental(),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	h.firstPaint(data, r)
	if err := h.loginTmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		h.logger.Error("failed to render login template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (h *Handler) loginPost(w http.ResponseWriter, r *http.Request) {
	bp := h.getBasePath()
	loginURL := bp + "/login"

	// Check rate limit before processing login attempt
	if h.rateLimiter != nil {
		clientIP := getClientIP(r)
		if h.rateLimiter.IsBlocked(clientIP) {
			w.Header().Set("Retry-After", "300") // 5 minutes in seconds
			http.Redirect(w, r, loginURL+"?error="+LoginErrorRateLimit, http.StatusFound)
			return
		}
	}

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, loginURL+"?error="+LoginErrorInvalid, http.StatusFound)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	if h.sessions == nil {
		http.Redirect(w, r, loginURL+"?error="+LoginErrorRequired, http.StatusFound)
		return
	}

	token, ok := h.sessions.Authenticate(username, password)
	if !ok {
		// Record failed attempt for rate limiting
		if h.rateLimiter != nil {
			clientIP := getClientIP(r)
			if h.rateLimiter.RecordFailure(clientIP) {
				// IP is now blocked
				w.Header().Set("Retry-After", "300")
			}
		}
		http.Redirect(w, r, loginURL+"?error="+LoginErrorInvalid, http.StatusFound)
		return
	}

	// Clear rate limit on successful login
	if h.rateLimiter != nil {
		clientIP := getClientIP(r)
		h.rateLimiter.Clear(clientIP)
	}

	// Cookie path must cover the base path for subdirectory hosting
	cookiePath := "/"
	if bp != "" {
		cookiePath = bp + "/"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     cookiePath,
		MaxAge:   sessionMaxAge,
		Expires:  time.Now().Add(time.Duration(sessionMaxAge) * time.Second),
		HttpOnly: true,
		Secure:   h.config.SecureCookies || (h.config.Host != "" && h.config.Host != "0.0.0.0" && h.config.Host != "127.0.0.1"),
		SameSite: http.SameSiteStrictMode,
	})

	http.Redirect(w, r, bp+"/", http.StatusFound)
}

// Logout clears the session and redirects to login.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	bp := h.getBasePath()
	if cookie, err := r.Cookie(sessionCookieName); err == nil && h.sessions != nil {
		h.sessions.Invalidate(cookie.Value)
	}
	cookiePath := "/"
	if bp != "" {
		cookiePath = bp + "/"
	}
	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookieName,
		Value:  "",
		Path:   cookiePath,
		MaxAge: -1,
	})
	http.Redirect(w, r, bp+"/login", http.StatusFound)
}

// ChangePassword handles password change requests.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if h.sessions == nil || h.store == nil {
		respondError(w, http.StatusInternalServerError, "auth not configured")
		return
	}

	// Limit request body size to 64KB
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if err.Error() == "http: request body too large" {
			respondError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		respondError(w, http.StatusBadRequest, "current and new passwords are required")
		return
	}

	if len(req.NewPassword) < 6 {
		respondError(w, http.StatusBadRequest, "new password must be at least 6 characters")
		return
	}

	// Verify current password and get old hash for re-encryption without minting a session token
	oldHash := h.sessions.PasswordHash()
	if !h.sessions.passwordMatches(req.CurrentPassword, oldHash) {
		respondError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}

	// Hash and store new password
	newHash, err := HashPassword(req.NewPassword)
	if err != nil {
		h.logger.Error("failed to hash new password", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to process new password")
		return
	}
	if err := h.store.UpsertUser(h.sessions.username, newHash); err != nil {
		h.logger.Error("failed to update password in database", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to save new password")
		return
	}

	// Update in-memory hash
	h.sessions.UpdatePassword(newHash)

	// Re-encrypt all encrypted data with new password key
	reEncryptErrors := ReEncryptAllData(h.store, oldHash, newHash)
	if len(reEncryptErrors) > 0 {
		h.logger.Warn("some data could not be re-encrypted during password change", "errors", reEncryptErrors)
		// Continue anyway - data might need manual re-entry or was already encrypted with new key
	}

	// Keep the running notifier on the new key so secrets saved before the next
	// restart (which are encrypted with the new hash) can still be read back.
	if h.notifier != nil {
		h.notifier.SetEncryptionKey(DeriveEncryptionKey(newHash, nil))
	}

	// Invalidate all sessions (force re-login)
	h.sessions.InvalidateAll()

	respondJSON(w, http.StatusOK, map[string]string{"message": "password updated successfully"})
}
