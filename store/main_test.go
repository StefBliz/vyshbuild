package main

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshbuild/internal/api"
)

func TestFiles(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, c := range []struct {
		name, key      string
		size, put, get int
	}{
		{"invalid id", "bad", 1, 400, 400},
		{"empty", id, 0, 201, 200},
		{"binary", id, 1024, 201, 200},
		{"exact limit", id, api.Limit, 201, 200},
		{"oversized", id, api.Limit + 1, 413, 404},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			data := bytes.Repeat([]byte{0xff}, c.size)
			path := "/files/" + c.key
			put := httptest.NewRecorder()
			handler(dir).ServeHTTP(put, httptest.NewRequest("PUT", path, bytes.NewReader(data)))
			if put.Code != c.put {
				t.Fatalf("PUT: %d", put.Code)
			}

			get := httptest.NewRecorder()
			handler(dir).ServeHTTP(get, httptest.NewRequest("GET", path, nil))
			if get.Code != c.get {
				t.Fatalf("GET: %d", get.Code)
			}
			if get.Code == 200 && !bytes.Equal(data, get.Body.Bytes()) {
				t.Fatal("file content changed")
			}
		})
	}
}
