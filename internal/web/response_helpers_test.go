package web

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_respondJSON(t *testing.T) {
	t.Parallel()
	type TestData struct {
		Message string `json:"message"`
		Count   int    `json:"count"`
	}

	rr := httptest.NewRecorder()
	data := TestData{Message: "test", Count: 42}
	respondJSON(rr, http.StatusCreated, data)

	if rr.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d", rr.Code)
	}

	contentType := rr.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", contentType)
	}

	var response TestData
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response.Message != "test" || response.Count != 42 {
		t.Error("JSON response mismatch")
	}
}

func TestHandler_respondError(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	respondError(rr, http.StatusBadRequest, "invalid input")

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["error"] != "invalid input" {
		t.Errorf("expected error 'invalid input', got %s", response["error"])
	}
}

func TestHandler_parseTimeRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"1h", time.Hour, false},
		{"6h", 6 * time.Hour, false},
		{"24h", 24 * time.Hour, false},
		{"7d", 7 * 24 * time.Hour, false},
		{"30d", 30 * 24 * time.Hour, false},
		{"invalid", 0, true},
		{"undefined", 0, true},
		{"", 6 * time.Hour, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			duration, err := parseTimeRange(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseTimeRange(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if !tt.wantErr && duration != tt.expected {
				t.Errorf("parseTimeRange(%q) = %v, want %v", tt.input, duration, tt.expected)
			}
		})
	}
}

func TestHandler_InvalidProvider_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=invalid", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["error"]; !ok {
		t.Error("expected error field in response")
	}
}

func TestHandler_formatDuration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    time.Duration
		expected string
	}{
		{"negative", -1 * time.Minute, "Resetting..."},
		{"days and hours", 4*24*time.Hour + 11*time.Hour, "4d 11h"},
		{"hours and minutes", 3*time.Hour + 16*time.Minute, "3h 16m"},
		{"only minutes", 45 * time.Minute, "45m"},
		{"zero", 0, "0m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatDuration(tt.input)
			if got != tt.expected {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestHandler_downsampleStep(t *testing.T) {
	t.Parallel()
	tests := []struct {
		n, max, want int
	}{
		{100, 500, 1},  // No downsampling needed
		{1000, 500, 2}, // Need to reduce
		{0, 500, 1},    // Empty
		{500, 0, 1},    // Max 0
		{1500, 500, 3}, // ceil(1500/500) = 3
	}

	for _, tt := range tests {
		got := downsampleStep(tt.n, tt.max)
		if got != tt.want {
			t.Errorf("downsampleStep(%d, %d) = %d, want %d", tt.n, tt.max, got, tt.want)
		}
	}
}

func TestHandler_MaxBytesReader_RejectsLargeBody(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Create valid JSON that exceeds 64KB when parsed
	// Use a key with a large string value to exceed the limit
	largeValue := strings.Repeat("x", 65*1024)
	largePayload := fmt.Sprintf(`{"timezone":"%s"}`, largeValue)

	tests := []struct {
		name    string
		method  string
		handler func(http.ResponseWriter, *http.Request)
	}{
		{
			name:    "UpdateSettings PUT",
			method:  http.MethodPut,
			handler: h.UpdateSettings,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/settings", strings.NewReader(largePayload))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()

			tt.handler(rr, req)

			// MaxBytesReader returns 413 Entity Too Large for oversized bodies
			if rr.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("expected status %d (RequestEntityTooLarge), got %d", http.StatusRequestEntityTooLarge, rr.Code)
			}
		})
	}
}

func TestIsMaxBytesError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"unrelated error", fmt.Errorf("some other error"), false},
		{"max bytes error", fmt.Errorf("http: request body too large"), true},
		{"wrapped max bytes error", fmt.Errorf("read: http: request body too large"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMaxBytesError(tt.err)
			if result != tt.expected {
				t.Errorf("isMaxBytesError(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

func TestSanitizeSMTPError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{"nil error", nil, "SMTP test failed"},
		{"auth error", fmt.Errorf("535 Authentication failed"), "Authentication failed: check username/password"},
		{"password error", fmt.Errorf("invalid password provided"), "Authentication failed: check username/password"},
		{"auto mode plain auth warning", fmt.Errorf("server does not offer TLS; select None to allow unencrypted SMTP authentication"), "Server requires plaintext SMTP auth. Choose None only if you trust the server and network."},
		{"connection refused", fmt.Errorf("dial tcp: connection refused"), "Connection failed: unable to reach SMTP server"},
		{"timeout error", fmt.Errorf("i/o timeout"), "Connection failed: unable to reach SMTP server"},
		{"no such host", fmt.Errorf("no such host"), "Connection failed: unable to reach SMTP server"},
		{"tls error", fmt.Errorf("TLS handshake failure"), "TLS error: try STARTTLS on port 587 or SSL/TLS on port 465"},
		{"certificate error", fmt.Errorf("x509: certificate has expired"), "TLS error: try STARTTLS on port 587 or SSL/TLS on port 465"},
		{"unknown error", fmt.Errorf("something unexpected happened"), "SMTP test failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sanitizeSMTPError(tt.err)
			if result != tt.expected {
				t.Errorf("sanitizeSMTPError(%v) = %q, want %q", tt.err, result, tt.expected)
			}
		})
	}
}

func TestSeverityFromPercent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pct      float64
		expected string
	}{
		{0, "positive"},
		{25, "positive"},
		{49.9, "positive"},
		{50, "info"},
		{79.9, "info"},
		{80, "warning"},
		{94.9, "warning"},
		{95, "negative"},
		{100, "negative"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("pct_%.1f", tt.pct), func(t *testing.T) {
			result := severityFromPercent(tt.pct)
			if result != tt.expected {
				t.Errorf("severityFromPercent(%.1f) = %q, want %q", tt.pct, result, tt.expected)
			}
		})
	}
}

func TestCompactNum(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    float64
		expected string
	}{
		{0, "0"},
		{500, "500"},
		{999, "999"},
		{1000, "1.0K"},
		{1500, "1.5K"},
		{999999, "1000.0K"},
		{1000000, "1.0M"},
		{2500000, "2.5M"},
		{1000000000, "1.0B"},
		{3500000000, "3.5B"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%.0f", tt.input), func(t *testing.T) {
			result := compactNum(tt.input)
			if result != tt.expected {
				t.Errorf("compactNum(%.0f) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestFormatDuration_AllBranches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		dur      time.Duration
		expected string
	}{
		{"negative", -1 * time.Hour, "Resetting..."},
		{"minutes only", 45 * time.Minute, "45m"},
		{"zero", 0, "0m"},
		{"hours only", 3 * time.Hour, "3h"},
		{"hours and minutes", 2*time.Hour + 30*time.Minute, "2h 30m"},
		{"days and hours", 2*24*time.Hour + 5*time.Hour, "2d 5h"},
		{"days and minutes (no hours)", 1*24*time.Hour + 30*time.Minute, "1d 30m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatDuration(tt.dur)
			if result != tt.expected {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.dur, result, tt.expected)
			}
		})
	}
}

func TestTruncateName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		maxLen   int
		expected string
	}{
		{"short", 10, "short"},
		{"exact_len!", 10, "exact_len!"},
		{"a-very-long-name", 10, "a-very-lo..."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateName(tt.name, tt.maxLen)
			if result != tt.expected {
				t.Errorf("truncateName(%q, %d) = %q, want %q", tt.name, tt.maxLen, result, tt.expected)
			}
		})
	}
}

func TestPercentUsed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		usage, limit float64
		expected     float64
	}{
		{50, 100, 50.0},
		{0, 100, 0.0},
		{100, 100, 100.0},
		{0, 0, 0.0},
		{50, 0, 0.0},
	}

	for _, tt := range tests {
		result := percentUsed(tt.usage, tt.limit)
		if math.Abs(result-tt.expected) > 0.01 {
			t.Errorf("percentUsed(%f, %f) = %f, want %f", tt.usage, tt.limit, result, tt.expected)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		dur    time.Duration
		expect string
	}{
		{5 * time.Minute, "5m"},
		{90 * time.Minute, "1h 30m"},
		{25 * time.Hour, "1d 1h"},
		{0, "0m"},
		{-5 * time.Minute, "Resetting..."},
	}

	for _, tt := range tests {
		result := formatDuration(tt.dur)
		if result != tt.expect {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.dur, result, tt.expect)
		}
	}
}

func TestCompactNum_Coverage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input  float64
		expect string
	}{
		{500, "500"},
		{1500, "1.5K"},
		{1500000, "1.5M"},
		{0, "0"},
	}

	for _, tt := range tests {
		result := compactNum(tt.input)
		if result != tt.expect {
			t.Errorf("compactNum(%f) = %q, want %q", tt.input, result, tt.expect)
		}
	}
}

func TestTruncateName_Coverage(t *testing.T) {
	t.Parallel()
	short := "short"
	if truncateName(short, 30) != short {
		t.Errorf("expected short name to be unchanged")
	}

	long := "this is a very long model name that exceeds thirty characters"
	result := truncateName(long, 30)
	if len(result) > 33 { // 30 + "..."
		t.Errorf("expected truncated name <= 33 chars, got %d", len(result))
	}
}

func TestPercentUsed_ClampBehavior(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		value        float64
		limit        float64
		expectResult float64
	}{
		{name: "normal percent", value: 25, limit: 100, expectResult: 25},
		{name: "negative value clamps to zero", value: -1, limit: 100, expectResult: 0},
		{name: "over limit clamps to hundred", value: 250, limit: 100, expectResult: 100},
		{name: "non-positive limit returns zero", value: 20, limit: 0, expectResult: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := percentUsed(tt.value, tt.limit)
			if got != tt.expectResult {
				t.Fatalf("percentUsed(%v, %v) = %v, want %v", tt.value, tt.limit, got, tt.expectResult)
			}
		})
	}
}

func TestCountWorkTime(t *testing.T) {
	t.Parallel()
	// Apr 6, 2026 = Monday, Apr 13 = Monday (full 7-day window)
	mon := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)
	nextMon := time.Date(2026, 4, 13, 0, 0, 0, 0, time.UTC)
	thu := time.Date(2026, 4, 9, 0, 0, 0, 0, time.UTC)
	sun := time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC)
	// Partial day: Monday 06:00 = 25% of the day
	monPartial := time.Date(2026, 4, 6, 6, 0, 0, 0, time.UTC)
	// Wed 12:00 = 2 full days (Mon, Tue) + 0.5 Wed
	wedNoon := time.Date(2026, 4, 8, 12, 0, 0, 0, time.UTC)
	// Saturday 12:00 - should not count in 5-day mode
	satNoon := time.Date(2026, 4, 11, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		from time.Time
		to   time.Time
		mode string
		want float64
	}{
		{"calendar full week", mon, nextMon, "calendar", 7.0},
		{"5-day full week", mon, nextMon, "5-day", 5.0},
		{"6-day full week", mon, nextMon, "6-day", 6.0},
		{"calendar Mon-Thu", mon, thu, "calendar", 3.0},
		{"5-day Mon-Thu", mon, thu, "5-day", 3.0},
		{"6-day Mon-Thu", mon, thu, "6-day", 3.0},
		{"calendar Mon-Sun", mon, sun, "calendar", 6.0},
		{"5-day Mon-Sun", mon, sun, "5-day", 5.0},
		{"6-day Mon-Sun", mon, sun, "6-day", 6.0},
		{"empty range", mon, mon, "5-day", 0.0},
		{"partial first day", mon, monPartial, "5-day", 0.25},
		{"2 full + partial day", mon, wedNoon, "5-day", 2.5},
		{"5-day to Sat noon", mon, satNoon, "5-day", 5.0}, // Sat doesn't count
		{"6-day to Sat noon", mon, satNoon, "6-day", 5.5}, // Sat counts, partial
		{"calendar to Sat noon", mon, satNoon, "calendar", 5.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countWorkTime(tt.from, tt.to, tt.mode)
			if got < tt.want-0.01 || got > tt.want+0.01 {
				t.Errorf("countWorkTime(%s, %s, %q) = %.4f, want %.4f",
					tt.from.Format("Mon 15:04"), tt.to.Format("Mon 15:04"), tt.mode, got, tt.want)
			}
		})
	}
}

func TestIsWorkDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		day  time.Weekday
		mode string
		want bool
	}{
		{time.Monday, "5-day", true},
		{time.Friday, "5-day", true},
		{time.Saturday, "5-day", false},
		{time.Sunday, "5-day", false},
		{time.Saturday, "6-day", true},
		{time.Sunday, "6-day", false},
		{time.Sunday, "calendar", true},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_%s", tt.day, tt.mode), func(t *testing.T) {
			if got := isWorkDay(tt.day, tt.mode); got != tt.want {
				t.Errorf("isWorkDay(%s, %q) = %v, want %v", tt.day, tt.mode, got, tt.want)
			}
		})
	}
}
