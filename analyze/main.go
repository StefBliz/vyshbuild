package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"vyshbuild/internal/api"
)

func main() {
	dir := api.Env("DATA_DIR", "data/reports")
	if err := os.MkdirAll(dir, 0750); err != nil {
		log.Fatal(err)
	}
	log.Fatal(api.Serve(":8082", handler(dir, api.Env("STORE_URL", "http://localhost:8081"))))
}

func handler(dir, store string) http.Handler {
	client := http.Client{Timeout: 4 * time.Second}
	m := http.NewServeMux()
	m.HandleFunc("POST /analyze", func(w http.ResponseWriter, r *http.Request) {
		var s api.Submission
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&s)
		if err != nil || !api.ID.MatchString(s.ID) || s.Student == "" || s.Assignment == "" || s.Filename == "" || s.Created.IsZero() {
			api.Error(w, 400, "Некорректные данные сдачи")
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), "GET", store+"/files/"+s.ID, nil)
		if err != nil {
			api.Error(w, 500, "Ошибка адреса Store")
			return
		}
		res, err := client.Do(req)
		if err != nil {
			api.Error(w, 503, "Store недоступен при анализе")
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			api.Error(w, 502, "Store не выдал файл")
			return
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, api.Limit+1))
		if err != nil || len(b) > api.Limit {
			api.Error(w, 502, "Ошибка чтения из Store")
			return
		}
		ok, details := check(s.Filename, b)
		report := api.Report{Submission: s, Status: "failed", Success: ok, Details: details}
		if ok {
			report.Status = "passed"
		}
		data, err := json.Marshal(report)
		if err != nil || api.Save(dir, s.ID+".json", data) != nil {
			api.Error(w, 500, "Не удалось записать отчёт")
			return
		}
		api.JSON(w, 201, report)
	})
	m.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !api.ID.MatchString(id) {
			api.Error(w, 400, "Некорректный ID")
			return
		}
		data, err := os.ReadFile(dir + "/" + id + ".json")
		if os.IsNotExist(err) {
			api.Error(w, 404, "Отчёт не найден")
			return
		}
		if err != nil || !json.Valid(data) {
			api.Error(w, 500, "Ошибка чтения отчёта")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	m.HandleFunc("GET /assignments/{assignment}/reports", func(w http.ResponseWriter, r *http.Request) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			api.Error(w, 500, "Ошибка каталога отчётов")
			return
		}
		summary := api.Summary{Reports: []api.Report{}}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			data, err := os.ReadFile(dir + "/" + e.Name())
			var report api.Report
			if err != nil || json.Unmarshal(data, &report) != nil {
				api.Error(w, 500, "Ошибка чтения отчёта")
				return
			}
			if report.Assignment != r.PathValue("assignment") {
				continue
			}
			summary.Reports = append(summary.Reports, report)
			if report.Success {
				summary.Passed++
			} else {
				summary.Failed++
			}
		}
		summary.Total = len(summary.Reports)
		sort.Slice(summary.Reports, func(i, j int) bool { return summary.Reports[i].Created.After(summary.Reports[j].Created) })
		api.JSON(w, 200, summary)
	})
	return m
}
