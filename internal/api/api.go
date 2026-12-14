package api

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"time"
)

const Limit = 8 << 20

var ID = regexp.MustCompile("^[a-f0-9]{32}$")

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	Filename   string    `json:"filename"`
	Created    time.Time `json:"created_at"`
}

type Report struct {
	Submission
	Status  string `json:"status"`
	Success bool   `json:"success"`
	Details string `json:"details"`
}

type Summary struct {
	Pending int      `json:"pending"`
	Total   int      `json:"total"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Reports []Report `json:"reports"`
}

func JSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, code int, msg string) {
	JSON(w, code, map[string]string{"error": msg})
}

func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func Serve(addr string, h http.Handler) error {
	s := http.Server{Addr: addr, Handler: h, ReadTimeout: 15 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second}
	return s.ListenAndServe()
}

func Save(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, "tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), dir+"/"+name)
}
