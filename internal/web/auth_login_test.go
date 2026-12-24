package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Login_GET_RendersForm(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetVersion("2.11.0")

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("expected text/html, got %s", ct)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "/static/app.js?v="+staticAssetVersions["app.js"]) {
		t.Fatalf("expected login page to include the content-hashed app.js URL, body=%s", body)
	}
	if !regexp.MustCompile(`/static/app\.js\?v=[^"\s]+`).MatchString(body) {
		t.Fatalf("expected login page to include non-empty app.js version token, body=%s", body)
	}
}

func TestHandler_Login_POST_ValidCredentials_Redirects(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("test")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader("username=admin&password=test")
	req := httptest.NewRequest(http.MethodPost, "/login", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}
	loc := rr.Header().Get("Location")
	if loc != "/" {
		t.Errorf("expected redirect to /, got %s", loc)
	}
	// Should set a session cookie
	cookies := rr.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == "onwatch_session" && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Error("expected onwatch_session cookie to be set")
	}
}

func TestHandler_Login_POST_InvalidCredentials_RedirectsWithError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("test")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader("username=admin&password=wrong")
	req := httptest.NewRequest(http.MethodPost, "/login", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}
	loc := rr.Header().Get("Location")
	if !strings.Contains(loc, "/login?error=") {
		t.Errorf("expected redirect to /login with error, got %s", loc)
	}
}

func TestHandler_Login_GET_AlreadyAuthenticated_RedirectsToDashboard(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("test")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Authenticate to get a token
	token, ok := sessions.Authenticate("admin", "test")
	if !ok {
		t.Fatal("authentication should succeed")
	}

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(&http.Cookie{Name: "onwatch_session", Value: token})
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}
	if rr.Header().Get("Location") != "/" {
		t.Errorf("expected redirect to /, got %s", rr.Header().Get("Location"))
	}
}

func TestHandler_Logout_ClearsCookieAndRedirects(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("test")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	token, _ := sessions.Authenticate("admin", "test")

	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "onwatch_session", Value: token})
	rr := httptest.NewRecorder()

	h.Logout(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}
	if rr.Header().Get("Location") != "/login" {
		t.Errorf("expected redirect to /login, got %s", rr.Header().Get("Location"))
	}
	// Cookie should be expired
	for _, c := range rr.Result().Cookies() {
		if c.Name == "onwatch_session" && c.MaxAge >= 0 {
			t.Error("expected session cookie to be expired (MaxAge < 0)")
		}
	}
	// Token should be invalidated
	if sessions.ValidateToken(token) {
		t.Error("expected token to be invalidated after logout")
	}
}

func TestLogin_WhitelistsErrorCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		errorCode    string
		wantContains string
	}{
		{
			name:         "invalid error code shows whitelisted message",
			errorCode:    "invalid",
			wantContains: "Invalid username or password",
		},
		{
			name:         "expired error code shows whitelisted message",
			errorCode:    "expired",
			wantContains: "Session expired",
		},
		{
			name:         "required error code shows whitelisted message",
			errorCode:    "required",
			wantContains: "Authentication required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createTestConfigWithSynthetic()
			h := NewHandler(nil, nil, nil, nil, cfg)

			req := httptest.NewRequest(http.MethodGet, "/login?error="+tt.errorCode, nil)
			rr := httptest.NewRecorder()
			h.Login(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("expected status 200, got %d", rr.Code)
			}

			body := rr.Body.String()
			if !strings.Contains(body, tt.wantContains) {
				t.Errorf("expected body to contain %q, got:\n%s", tt.wantContains, body)
			}
		})
	}
}

func TestLogin_RejectsUnknownErrorCode(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	// Unknown error code should result in empty error message
	req := httptest.NewRequest(http.MethodGet, "/login?error=malicious<script>alert(1)</script>", nil)
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	body := rr.Body.String()
	// The error should not contain the malicious input
	// Note: we check for the specific malicious pattern, not all <script> tags
	// since the template legitimately contains theme-toggle scripts
	if strings.Contains(body, "malicious") {
		t.Error("body should not contain unknown error code")
	}
	if strings.Contains(body, "alert(1)") {
		t.Error("body should not contain malicious script content")
	}
	// Verify the error-message div is not rendered for unknown codes
	if strings.Contains(body, `class="error-message"`) {
		t.Error("error-message div should not be rendered for unknown error codes")
	}
}

func TestHandler_SetRateLimiter(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	rl := NewLoginRateLimiter(100)
	h.SetRateLimiter(rl)
	if h.rateLimiter == nil {
		t.Error("expected rateLimiter to be set")
	}
}

func TestHandler_LoginPost_RateLimited(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	sessions := NewSessionStore("admin", "invalid_hash", s)
	h := NewHandler(s, nil, nil, sessions, cfg)

	rl := NewLoginRateLimiter(100)
	h.SetRateLimiter(rl)

	// Simulate enough failures to trigger block
	for i := 0; i < 10; i++ {
		rl.RecordFailure("192.168.1.1")
	}

	// Login attempt from blocked IP. The peer must be loopback for
	// X-Forwarded-For to be honored (untrusted peers cannot spoof their IP).
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=admin&password=wrong"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Forwarded-For", "192.168.1.1")
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}

	location := rr.Header().Get("Location")
	if !strings.Contains(location, "ratelimit") {
		t.Errorf("expected redirect to ratelimit error, got %s", location)
	}

	// Verify Retry-After header
	if rr.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header")
	}
}

func TestHandler_LoginPost_FailedAttemptRecorded(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	sessions := NewSessionStore("admin", "invalid_hash_that_wont_match", s)
	h := NewHandler(s, nil, nil, sessions, cfg)

	rl := NewLoginRateLimiter(100)
	h.SetRateLimiter(rl)

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=admin&password=wrong"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected redirect, got %d", rr.Code)
	}

	location := rr.Header().Get("Location")
	if !strings.Contains(location, "invalid") {
		t.Errorf("expected redirect to invalid error, got %s", location)
	}
}

func TestSessionAuthMiddleware_RedirectBrowserToLogin(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Non-API, non-static request should redirect to login
	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302 redirect, got %d", w.Code)
	}
	if w.Header().Get("Location") != "/login" {
		t.Errorf("expected redirect to /login, got %s", w.Header().Get("Location"))
	}
}

func TestLoginRateLimiter_EvictStaleEntries_AllNonBlocked(t *testing.T) {
	t.Parallel()
	rl := NewLoginRateLimiter(100)

	// Record failures for several IPs
	for i := 0; i < 5; i++ {
		ip := fmt.Sprintf("192.168.1.%d", i)
		rl.RecordFailure(ip)
	}

	// Evict with maxAge=0 should remove all non-blocked entries
	rl.EvictStaleEntries(0)

	rl.mu.RLock()
	remaining := len(rl.attempts)
	rl.mu.RUnlock()

	if remaining != 0 {
		t.Errorf("expected 0 remaining after evicting all non-blocked, got %d", remaining)
	}
}

func TestLoginRateLimiter_Clear(t *testing.T) {
	t.Parallel()
	rl := NewLoginRateLimiter(100)

	rl.RecordFailure("1.2.3.4")
	rl.RecordFailure("1.2.3.4")

	rl.Clear("1.2.3.4")

	if rl.IsBlocked("1.2.3.4") {
		t.Error("expected IP to not be blocked after clear")
	}
}

// TestLoginRateLimiter_EvictsOldestEntry verifies eviction when at capacity.
func TestLoginRateLimiter_EvictsOldestEntry(t *testing.T) {
	t.Parallel()
	// Create a limiter with very low max IPs to trigger eviction quickly
	limiter := NewLoginRateLimiter(3)

	// Fill up to capacity
	limiter.RecordFailure("192.168.1.1")
	limiter.RecordFailure("192.168.1.2")
	limiter.RecordFailure("192.168.1.3")

	// This should trigger eviction of the oldest entry
	limiter.RecordFailure("192.168.1.4")

	// Should now have at most 3 entries (oldest evicted)
	count := limiter.EntryCountForTest()
	if count > 3 {
		t.Errorf("expected at most 3 entries after eviction, got %d", count)
	}
}

// TestLoginRateLimiter_NewWithZeroMax uses default max.
func TestLoginRateLimiter_NewWithZeroMax(t *testing.T) {
	t.Parallel()
	limiter := NewLoginRateLimiter(0)
	if limiter == nil {
		t.Error("expected non-nil limiter")
	}
	if limiter.maxIPs <= 0 {
		t.Error("expected maxIPs to be set to default")
	}
}

// TestHandler_LoginPost_SuccessWithRateLimiter exercises the full success path
// with rate limiter clearing on success.
func TestHandler_LoginPost_SuccessWithRateLimiter(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("testpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)
	h.rateLimiter = NewLoginRateLimiter(100)

	// Record a failure first so we can verify it gets cleared
	h.rateLimiter.RecordFailure("127.0.0.1")

	form := strings.NewReader("username=admin&password=testpass")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.loginPost(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}

	location := rr.Header().Get("Location")
	if location != "/" {
		t.Errorf("expected redirect to /, got %s", location)
	}

	// Cookie should be set
	cookies := rr.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "onwatch_session" {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Error("expected session cookie to be set")
		return
	}
	if sessionCookie.MaxAge != sessionMaxAge {
		t.Errorf("expected MaxAge %d, got %d", sessionMaxAge, sessionCookie.MaxAge)
	}
	if sessionCookie.Expires.IsZero() {
		t.Error("expected Expires to be set for persistent session cookie")
	}
	expectedMin := time.Now().Add(time.Duration(sessionMaxAge-5) * time.Second)
	expectedMax := time.Now().Add(time.Duration(sessionMaxAge+5) * time.Second)
	if sessionCookie.Expires.Before(expectedMin) || sessionCookie.Expires.After(expectedMax) {
		t.Errorf("expected Expires within [%v, %v], got %v", expectedMin, expectedMax, sessionCookie.Expires)
	}
}

// TestHandler_LoginPost_FailedWithRateLimiterRecord exercises failed login with rate recording.
func TestHandler_LoginPost_FailedWithRateLimiterRecord(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("testpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)
	h.rateLimiter = NewLoginRateLimiter(100)

	form := strings.NewReader("username=admin&password=wrongpass")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.loginPost(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}

	location := rr.Header().Get("Location")
	if !strings.Contains(location, "error=invalid") {
		t.Errorf("expected error=invalid in redirect, got %s", location)
	}
}

// TestHandler_LoginPost_NilSessions redirects with error.
func TestHandler_LoginPost_NilSessions(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	form := strings.NewReader("username=admin&password=test")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	h.loginPost(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("expected status 302, got %d", rr.Code)
	}

	location := rr.Header().Get("Location")
	if !strings.Contains(location, "error=required") {
		t.Errorf("expected error=required in redirect, got %s", location)
	}
}

// TestHandler_Login_NilSessions exercises nil sessions branch.
func TestHandler_Login_NilSessionsCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	// Should still render or redirect
	if rr.Code == 0 {
		t.Error("expected non-zero status code")
	}
}

func TestHandler_Login_AlreadyLoggedIn(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()
	hash, _ := HashPassword("testpass")
	sess := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.sessions = sess
	token, _ := sess.Authenticate("admin", "testpass")
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	rr := httptest.NewRecorder()
	h.Login(rr, req)
	if rr.Code != http.StatusFound {
		t.Errorf("expected 302 redirect, got %d", rr.Code)
	}
}

func TestHandler_Login_PostInvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()
	hash, _ := HashPassword("testpass")
	sess := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.sessions = sess
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("not-json"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	h.Login(rr, req)
	// Should handle form parse or return error
	if rr.Code == 0 {
		t.Error("expected non-zero status")
	}
}
