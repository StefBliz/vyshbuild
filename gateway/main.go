package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"vyshbuild/internal/api"
)

func main() {
	store := api.Env("STORE_URL", "http://localhost:8081")
	analyze := api.Env("ANALYZE_URL", "http://localhost:8082")
	dir := api.Env("DATA_DIR", "data/pending")
	if err := os.MkdirAll(dir, 0750); err != nil {
		log.Fatal(err)
	}
	log.Fatal(api.Serve(":8080", handler(store, analyze, dir)))
}

var client = http.Client{Timeout: 7 * time.Second}

func call(w http.ResponseWriter, r *http.Request, service, method, address string, body io.Reader) *http.Response {
	req, err := http.NewRequestWithContext(r.Context(), method, address, body)
	if err != nil {
		api.Error(w, 500, "Неверный адрес "+service)
		return nil
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		api.Error(w, 503, service+" недоступен или не ответил вовремя")
		return nil
	}
	if res.StatusCode >= 400 {
		defer res.Body.Close()
		var problem struct{ Error string }
		if json.NewDecoder(res.Body).Decode(&problem) != nil || problem.Error == "" {
			problem.Error = "Ошибка сервиса " + service
		}
		api.Error(w, res.StatusCode, problem.Error)
		return nil
	}
	return res
}

func forward(w http.ResponseWriter, res *http.Response) {
	if res == nil {
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		api.Error(w, 502, "Ответ сервиса прерван")
		return
	}
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.WriteHeader(res.StatusCode)
	w.Write(data)
}

func handler(store, analyze, dir string) http.Handler {
	m := http.NewServeMux()
	runAnalysis := func(w http.ResponseWriter, r *http.Request, id string, data []byte) {
		w.Header().Set("X-Artifact-ID", id)
		res := call(w, r, "Analyze", "POST", analyze+"/analyze", bytes.NewReader(data))
		if res == nil {
			return
		}
		defer res.Body.Close()
		var report api.Report
		if json.NewDecoder(res.Body).Decode(&report) != nil || report.ID != id || (report.Status != "passed" && report.Status != "failed") {
			api.Error(w, 502, "Некорректный отчёт Analyze")
			return
		}
		if err := os.Remove(dir + "/" + id + ".json"); err != nil && !os.IsNotExist(err) {
			log.Print(err)
		}
		api.JSON(w, 201, report)
	}
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "gateway/index.html")
	})
	m.HandleFunc("POST /submissions", func(w http.ResponseWriter, r *http.Request) {
		const formLimit = api.Limit + (64 << 10)
		body := &io.LimitedReader{R: r.Body, N: formLimit + 1}
		r.Body = io.NopCloser(body)
		err := r.ParseMultipartForm(api.Limit)
		if body.N == 0 || r.ContentLength > formLimit {
			api.Error(w, 413, "Превышен лимит загрузки 8 МиБ")
			return
		}
		if err != nil {
			api.Error(w, 400, "Нужна multipart-форма с файлом до 8 МиБ")
			return
		}
		student := strings.TrimSpace(r.PostFormValue("student"))
		assignment := strings.TrimSpace(r.PostFormValue("assignment"))
		invalidPath := strings.ContainsAny(assignment, "/\\") || assignment == "." || assignment == ".."
		if student == "" || assignment == "" || len(student) > 200 || len(assignment) > 200 || invalidPath {
			api.Error(w, 400, "Укажите студента и задание до 200 байт без путей")
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			api.Error(w, 400, "Добавьте файл")
			return
		}
		defer file.Close()
		if header.Size > api.Limit || len(header.Filename) > 255 {
			api.Error(w, 413, "Лимит файла 8 МиБ, имени 255 байт")
			return
		}
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			api.Error(w, 500, "Ошибка создания ID")
			return
		}
		id := hex.EncodeToString(key[:])
		s := api.Submission{ID: id, Student: student, Assignment: assignment, Filename: header.Filename, Created: time.Now().UTC()}
		saved := call(w, r, "Store", "PUT", store+"/files/"+id, file)
		if saved == nil {
			return
		}
		saved.Body.Close()
		w.Header().Set("X-Artifact-ID", id)
		data, err := json.Marshal(s)
		if err != nil {
			api.Error(w, 500, "Ошибка подготовки данных сдачи")
			return
		}
		if api.Save(dir, id+".json", data) != nil {
			api.Error(w, 500, "Не удалось сохранить данные сдачи")
			return
		}
		runAnalysis(w, r, id, data)
	})
	m.HandleFunc("POST /submissions/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !api.ID.MatchString(id) {
			api.Error(w, 400, "Некорректный ID")
			return
		}
		data, err := os.ReadFile(dir + "/" + id + ".json")
		if os.IsNotExist(err) {
			forward(w, call(w, r, "Analyze", "GET", analyze+"/reports/"+id, nil))
			return
		}
		if err != nil {
			api.Error(w, 500, "Не удалось прочитать данные сдачи")
			return
		}
		runAnalysis(w, r, id, data)
	})
	m.HandleFunc("GET /assignments/{assignment}/reports", func(w http.ResponseWriter, r *http.Request) {
		assignment := r.PathValue("assignment")
		res := call(w, r, "Analyze", "GET", analyze+"/assignments/"+url.PathEscape(assignment)+"/reports", nil)
		if res == nil {
			return
		}
		defer res.Body.Close()
		var summary api.Summary
		if json.NewDecoder(res.Body).Decode(&summary) != nil {
			api.Error(w, 502, "Некорректная сводка Analyze")
			return
		}
		if err := addPending(dir, assignment, &summary); err != nil {
			api.Error(w, 500, "Не удалось прочитать незавершённые сдачи")
			return
		}
		api.JSON(w, 200, summary)
	})
	m.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		forward(w, call(w, r, "Analyze", "GET", analyze+"/reports/"+url.PathEscape(r.PathValue("id")), nil))
	})
	m.HandleFunc("GET /files/{id}", func(w http.ResponseWriter, r *http.Request) {
		res := call(w, r, "Store", "GET", store+"/files/"+url.PathEscape(r.PathValue("id")), nil)
		if res != nil {
			w.Header().Set("Content-Disposition", "attachment")
		}
		forward(w, res)
	})
	return m
}

func addPending(dir, assignment string, summary *api.Summary) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	done := make(map[string]bool)
	for _, report := range summary.Reports {
		done[report.ID] = true
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(dir + "/" + entry.Name())
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var s api.Submission
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		if s.Assignment != assignment || done[s.ID] {
			continue
		}
		summary.Reports = append(summary.Reports, api.Report{Submission: s, Status: "pending", Details: "Отчёт ещё не получен"})
		summary.Pending++
	}
	summary.Total = len(summary.Reports)
	sort.Slice(summary.Reports, func(i, j int) bool { return summary.Reports[i].Created.After(summary.Reports[j].Created) })
	return nil
}
