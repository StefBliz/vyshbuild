package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshbuild/internal/api"
)

func TestInvalidRequests(t *testing.T) {
	h := handler(t.TempDir(), "")
	for _, c := range []struct {
		name, method, path string
		status             int
	}{
		{"missing", "GET", "/reports/" + strings.Repeat("a", 32), 404},
		{"invalid id", "GET", "/reports/bad", 400},
		{"invalid body", "POST", "/analyze", 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(c.method, c.path, strings.NewReader("{}")))
			if w.Code != c.status || !json.Valid(w.Body.Bytes()) {
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestReports(t *testing.T) {
	a, b := strings.Repeat("a", 32), strings.Repeat("b", 32)
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files/"+a {
			w.Write([]byte(program))
			return
		}
		w.Write([]byte("package lib"))
	}))
	defer store.Close()
	dir := t.TempDir()
	request := func(method, path, body string, status int, result any) {
		t.Helper()
		w := httptest.NewRecorder()
		handler(dir, store.URL).ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
	var first, second api.Report
	request("POST", "/analyze", `{"id":"`+a+`","student":"A","assignment":"hw","filename":"main.go","created_at":"2026-01-01T10:00:00Z"}`, 201, &first)
	request("POST", "/analyze", `{"id":"`+b+`","student":"A","assignment":"hw","filename":"lib.go","created_at":"2026-01-01T11:00:00Z"}`, 201, &second)
	if first.Status != "passed" || !first.Success || second.Status != "failed" || second.Success || second.Details == "" {
		t.Fatal(first, second)
	}

	var saved api.Report
	request("GET", "/reports/"+a, "", 200, &saved)
	if saved != first {
		t.Fatal(saved)
	}

	var s api.Summary
	request("GET", "/assignments/hw/reports", "", 200, &s)
	if s.Total != 2 || s.Passed != 1 || s.Failed != 1 || len(s.Reports) != 2 || s.Reports[0] != second || s.Reports[1] != first {
		t.Fatal(s)
	}

	var other api.Summary
	request("GET", "/assignments/other/reports", "", 200, &other)
	if other.Total != 0 || other.Reports == nil || len(other.Reports) != 0 {
		t.Fatal(other)
	}
}
