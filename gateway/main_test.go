package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshbuild/internal/api"
)

func upload(t *testing.T, h http.Handler, student, assignment string, size int) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	form.WriteField("student", student)
	form.WriteField("assignment", assignment)
	if size >= 0 {
		file, err := form.CreateFormFile("file", "main.go")
		if err != nil {
			t.Fatal(err)
		}
		file.Write(bytes.Repeat([]byte("x"), size))
	}
	form.Close()
	r := httptest.NewRequest("POST", "/submissions", &b)
	r.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestForm(t *testing.T) {
	h := handler("", "", t.TempDir())
	for _, c := range []struct {
		label, student, assignment string
		size, status               int
	}{
		{"empty student", " ", "hw", 1, 400},
		{"empty assignment", "Ann", " ", 1, 400},
		{"path", "Ann", "../hw", 1, 400},
		{"long name", strings.Repeat("a", 201), "hw", 1, 400},
		{"missing file", "Ann", "hw", -1, 400},
		{"oversized", "Ann", "hw", api.Limit + 1, 413},
		{"oversized form", "Ann", "hw", api.Limit + 100000, 413},
	} {
		t.Run(c.label, func(t *testing.T) {
			w := upload(t, h, c.student, c.assignment, c.size)
			if w.Code != c.status || !strings.Contains(w.Body.String(), "error") {
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestServiceFailures(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		storeStatus, analyzeStatus, want int
		service                          string
	}{
		{"store offline", 0, 200, 503, "Store"},
		{"store write error", 500, 200, 500, "Store"},
		{"analyze offline", 201, 0, 503, "Analyze"},
		{"analyze write error", 201, 500, 500, "Analyze"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "PUT" || !strings.HasPrefix(r.URL.Path, "/files/") {
					t.Error("wrong Store request")
				}
				w.WriteHeader(tc.storeStatus)
			}))
			defer store.Close()
			if tc.storeStatus == 0 {
				store.Close()
			}
			analyze := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.storeStatus != 201 {
					t.Error("analysis called before file was stored")
				}
				w.WriteHeader(tc.analyzeStatus)
			}))
			defer analyze.Close()
			if tc.analyzeStatus == 0 {
				analyze.Close()
			}
			w := upload(t, handler(store.URL, analyze.URL, t.TempDir()), "Anna", "hw", 4)
			if w.Code != tc.want || !strings.Contains(w.Body.String(), tc.service) {
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
			if api.ID.MatchString(w.Header().Get("X-Artifact-ID")) != (tc.storeStatus == 201) {
				t.Error("wrong artifact ID header")
			}
		})
	}
}

func TestRetryAfterRestart(t *testing.T) {
	dir := t.TempDir()
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }))
	defer store.Close()
	offline := httptest.NewServer(http.NotFoundHandler())
	offline.Close()
	w := upload(t, handler(store.URL, offline.URL, dir), "Anna", "hw", 8)
	id := w.Header().Get("X-Artifact-ID")
	if w.Code != 503 || !api.ID.MatchString(id) {
		t.Fatal(w.Code, id)
	}
	var saved api.Submission
	var ready bool
	analyze := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/assignments/hw/reports":
			s := api.Summary{Reports: []api.Report{}}
			if ready {
				s.Total = 1
				s.Passed = 1
				s.Reports = append(s.Reports, api.Report{Submission: saved, Success: true, Status: "passed"})
			}
			api.JSON(w, 200, s)
		case "/analyze":
			if json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("invalid metadata")
			}
			ready = true
			api.JSON(w, 201, api.Report{Submission: saved, Success: true, Status: "passed"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer analyze.Close()
	h := handler(store.URL, analyze.URL, dir)
	summary := func() api.Summary {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/assignments/hw/reports", nil))
		var s api.Summary
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s.Total != 1 || len(s.Reports) != 1 {
			t.Fatal(w.Body.String())
		}
		return s
	}
	before := summary()
	pending := before.Reports[0]
	if pending.Status != "pending" || before.Pending != 1 || before.Failed != 0 || pending.Student != "Anna" || pending.Assignment != "hw" || pending.ID != id || pending.Created.IsZero() {
		t.Fatal(before)
	}
	retry := httptest.NewRecorder()
	h.ServeHTTP(retry, httptest.NewRequest("POST", "/submissions/"+id+"/retry", nil))
	if retry.Code != 201 {
		t.Fatal(retry.Body.String())
	}
	after := summary()
	if after.Pending != 0 || after.Passed != 1 || after.Reports[0].Submission != pending.Submission {
		t.Fatal(after)
	}
}
