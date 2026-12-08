package soundingui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageLabelsTheExampleAndFitRefusesAShortSeries(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()

	page, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(page.Body)
	html := buf.String()
	for _, needle := range []string{"data-theme", "Low", "example series, not a live quota", "Reset appearance", "System"} {
		if !strings.Contains(html, needle) {
			t.Fatalf("page missing %q", needle)
		}
	}

	body := []byte(`{"task_cost":1,"reset_at":"2026-12-08T18:00:00Z","samples":[{"at":"2026-12-08T12:00:00Z","used":1,"limit":10}],"labeled_example":true}`)
	res, err := http.Post(srv.URL+"/api/fit", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got map[string]any
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["verdict"] != "insufficient_data" {
		t.Fatalf("verdict %v", got["verdict"])
	}
	if got["source"] != "example_series" {
		t.Fatalf("source %v", got["source"])
	}
}

func TestFitLinearSeries(t *testing.T) {
	body := []byte(`{"task_cost":0.05,"reset_at":"2099-01-01T06:00:00Z","samples":[
		{"at":"2099-01-01T00:00:00Z","used":0.08,"limit":1},
		{"at":"2099-01-01T01:00:00Z","used":0.12,"limit":1},
		{"at":"2099-01-01T02:00:00Z","used":0.16,"limit":1},
		{"at":"2099-01-01T03:00:00Z","used":0.20,"limit":1}
	]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/fit", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	Handler().ServeHTTP(rr, req)
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["verdict"] != "fits" && got["verdict"] != "tight" {
		t.Fatalf("verdict %v reason %v", got["verdict"], got["reason"])
	}
	if got["source"] != "posted_samples" {
		t.Fatalf("source %v", got["source"])
	}
}
