package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type incidentSnapshot struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Service  string `json:"service"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	Version  uint64 `json:"version"`
}

func apiURL() string {
	if value := os.Getenv("INCIDENT_API_URL"); value != "" {
		return strings.TrimRight(value, "/")
	}

	return "http://localhost:8080"
}

func externalRequest(t *testing.T, method, path string, body any) (int, incidentSnapshot, http.Header) {
	t.Helper()
	var input bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&input).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, apiURL()+path, &input)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Request-ID", "black-box-test")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("нет связи с incident-api: %v; запустите оба приложения", err)
	}
	defer resp.Body.Close()
	var state incidentSnapshot
	if resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
			t.Fatal(err)
		}
	}

	return resp.StatusCode, state, resp.Header
}

func externalDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://hw06:hw06@localhost:5432/hw06?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("нет связи с Postgres: %v; выполните docker compose up -d --wait", err)
	}

	return db
}

func auditCount(t *testing.T, db *sql.DB, incidentID string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(
		"SELECT count(*) FROM incident_audit WHERE incident_id = $1",
		incidentID,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}

	return count
}

func TestLifecycleAndAudit(t *testing.T) {
	code, created, header := externalRequest(t, "POST", "/incidents", map[string]string{
		"title": "  Не проходят платежи  ", "service": " payments ",
	})

	if code != 201 ||
		created.ID == "" ||
		created.Title != "Не проходят платежи" ||
		created.Service != "payments" ||
		created.Version != 1 {
		t.Fatalf("code=%d incident=%+v", code, created)
	}

	if header.Get("X-Request-ID") != "black-box-test" {
		t.Fatalf("X-Request-ID=%q", header.Get("X-Request-ID"))
	}

	code, _, _ = externalRequest(
		t,
		"PUT",
		"/incidents/"+created.ID+"/status",
		map[string]string{"status": "INVESTIGATING"},
	)

	if code != 409 {
		t.Fatalf("INVESTIGATING без ответственного: code=%d", code)
	}

	code, assigned, _ := externalRequest(
		t,
		"PUT",
		"/incidents/"+created.ID+"/assignee",
		map[string]string{"user": " Nick "},
	)

	if code != 200 || assigned.Assignee != "Nick" || assigned.Version != 2 {
		t.Fatalf("code=%d incident=%+v", code, assigned)
	}

	_, repeated, _ := externalRequest(t, "PUT", "/incidents/"+created.ID+"/assignee", map[string]string{"user": "Nick"})
	if repeated.Version != 2 {
		t.Fatalf("повторное назначение изменило версию: %+v", repeated)
	}

	_, investigating, _ := externalRequest(
		t,
		"PUT",
		"/incidents/"+created.ID+"/status",
		map[string]string{"status": "INVESTIGATING"},
	)

	if investigating.Version != 3 {
		t.Fatalf("INVESTIGATING: %+v", investigating)
	}

	code, resolved, _ := externalRequest(
		t,
		"PUT",
		"/incidents/"+created.ID+"/status",
		map[string]string{"status": "RESOLVED"},
	)

	if code != 200 || resolved.Version != 4 {
		t.Fatalf("RESOLVED: code=%d incident=%+v", code, resolved)
	}

	db := externalDB(t)

	for range 100 {
		if auditCount(t, db, created.ID) == 1 {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	if count := auditCount(t, db, created.ID); count != 1 {
		t.Fatalf("audit=%d, ожидалась одна запись", count)
	}

	_, repeated, _ = externalRequest(t, "PUT", "/incidents/"+created.ID+"/status", map[string]string{"status": "RESOLVED"})
	if repeated.Version != 4 {
		t.Fatalf("повторный RESOLVED изменил версию: %+v", repeated)
	}

	time.Sleep(300 * time.Millisecond)

	if count := auditCount(t, db, created.ID); count != 1 {
		t.Fatalf("после повторного RESOLVED audit=%d", count)
	}

	code, fetched, _ := externalRequest(t, "GET", "/incidents/"+created.ID, nil)
	if code != 200 || fetched != resolved {
		t.Fatalf("GET: code=%d got=%+v want=%+v", code, fetched, resolved)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	code, _, _ := externalRequest(t, "POST", "/incidents", map[string]string{"title": "", "service": "payments"})
	if code != 400 {
		t.Fatalf("пустое название: code=%d", code)
	}

	code, _, _ = externalRequest(t, "GET", "/incidents/missing-incident", nil)
	if code != 404 {
		t.Fatalf("неизвестный ID: code=%d", code)
	}

	code, _, _ = externalRequest(t, "PUT", "/incidents/missing-incident/status", map[string]string{"status": "UNKNOWN"})
	if code != 400 {
		t.Fatalf("неизвестный статус должен проверяться до ID: code=%d", code)
	}
}

func TestMalformedJSON(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", apiURL()+"/incidents", strings.NewReader(`{"title":`))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("нет связи с incident-api: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 400 {
		t.Fatalf("code=%d", resp.StatusCode)
	}

	var body map[string]string

	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if body["error"] == "" || body["request_id"] == "" {
		t.Fatalf("неверный формат ошибки: %v", body)
	}
}
