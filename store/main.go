package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"vyshbuild/internal/api"
)

func main() {
	dir := api.Env("DATA_DIR", "data/files")
	if err := os.MkdirAll(dir, 0750); err != nil {
		log.Fatal(err)
	}
	log.Fatal(api.Serve(":8081", handler(dir)))
}

func handler(dir string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("PUT /files/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, api.Limit))
		if err != nil {
			api.Error(w, 413, "Ошибка чтения файла или превышен лимит 8 МиБ")
			return
		}
		if err := api.Save(dir, r.PathValue("id"), b); err != nil {
			api.Error(w, 500, "Не удалось сохранить файл")
			return
		}
		w.WriteHeader(201)
	})
	m.HandleFunc("GET /files/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		file, err := os.Open(dir + "/" + id)
		if os.IsNotExist(err) {
			api.Error(w, 404, "Файл не найден")
			return
		}
		if err != nil {
			api.Error(w, 500, "Ошибка чтения файла")
			return
		}
		defer file.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, id, time.Time{}, file)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/files/") || !api.ID.MatchString(strings.TrimPrefix(r.URL.Path, "/files/")) {
			api.Error(w, 400, "Некорректный адрес файла")
			return
		}
		m.ServeHTTP(w, r)
	})
}
