package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"homework06/internal/contract"
	"homework06/internal/requestid"
)

type fakeClient struct {
	call func(context.Context, string, ...string) (*contract.Incident, error)
}

func (f fakeClient) Create(c context.Context, a, b string) (*contract.Incident, error) {
	return f.call(c, "Create", a, b)
}

func (f fakeClient) Get(c context.Context, a string) (*contract.Incident, error) {
	return f.call(c, "Get", a)
}

func (f fakeClient) Assign(c context.Context, a, b string) (*contract.Incident, error) {
	return f.call(c, "Assign", a, b)
}

func (f fakeClient) ChangeStatus(c context.Context, a, b string) (*contract.Incident, error) {
	return f.call(c, "ChangeStatus", a, b)
}

func TestRoutes(t *testing.T) {
	cases := []struct {
		name, method, path, body, action string
		args                             []string
		code                             int
	}{
		{
			"create", "POST", "/incidents",
			`{"title":"Сбой","service":"payments"}`,
			"Create", []string{"Сбой", "payments"}, 201,
		},
		{"get", "GET", "/incidents/abc", "", "Get", []string{"abc"}, 200},
		{"assign", "PUT", "/incidents/abc/assignee", `{"user":"Nick"}`, "Assign", []string{"abc", "Nick"}, 200},
		{"status", "PUT", "/incidents/abc/status", `{"status":"OPEN"}`, "ChangeStatus", []string{"abc", "OPEN"}, 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			client := fakeClient{call: func(ctx context.Context, action string, args ...string) (*contract.Incident, error) {
				called = true

				if action != tc.action || strings.Join(args, "|") != strings.Join(tc.args, "|") {
					t.Fatalf("action=%s args=%v", action, args)
				}
				if requestid.FromContext(ctx) != "test-id" {
					t.Error("request ID lost")
				}
				if _, ok := ctx.Deadline(); !ok {
					t.Error("deadline missing")
				}

				return &contract.Incident{ID: "abc", Version: 1, Status: "OPEN"}, nil
			}}
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Request-ID", "test-id")
			w := httptest.NewRecorder()

			New(client, time.Second).ServeHTTP(w, req)

			if !called || w.Code != tc.code || w.Header().Get("X-Request-ID") != "test-id" {
				t.Fatalf("called=%v code=%d body=%s headers=%v", called, w.Code, w.Body, w.Header())
			}
		})
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		code    int
		message string
	}{
		{"invalid", &contract.Error{Code: "InvalidArgument", Message: "bad input"}, 400, "bad input"},
		{"missing", &contract.Error{Code: "NotFound", Message: "not found"}, 404, "not found"},
		{"conflict", &contract.Error{Code: "FailedPrecondition", Message: "closed"}, 409, "closed"},
		{"unavailable", &contract.Error{Code: "Unavailable", Message: "unavailable"}, 503, "unavailable"},
		{"deadline", context.DeadlineExceeded, 504, "request timeout"},
		{"internal", errors.New("secret database details"), 500, "internal server error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := fakeClient{call: func(context.Context, string, ...string) (*contract.Incident, error) {
				return nil, tc.err
			}}

			w := httptest.NewRecorder()

			New(client, time.Second).ServeHTTP(w, httptest.NewRequest("GET", "/incidents/x", nil))

			var body map[string]string

			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.code || body["error"] != tc.message || body["request_id"] == "" {
				t.Fatalf("code=%d body=%v", w.Code, body)
			}
		})
	}
}

func TestMalformedJSON(t *testing.T) {
	for _, body := range []string{`{`, `{} {}`, `[]`, `null`, `"text"`, `{"title":12}`} {
		t.Run(body, func(t *testing.T) {
			client := fakeClient{call: func(context.Context, string, ...string) (*contract.Incident, error) {
				t.Fatal("backend called for malformed JSON")

				return nil, nil
			}}

			w := httptest.NewRecorder()

			New(client, time.Second).ServeHTTP(w, httptest.NewRequest("POST", "/incidents", strings.NewReader(body)))

			if w.Code != 400 {
				t.Fatalf("code=%d", w.Code)
			}
		})
	}
}

func TestUnaryDeadlineAndCancellation(t *testing.T) {
	client := fakeClient{call: func(ctx context.Context, _ string, _ ...string) (*contract.Incident, error) {
		<-ctx.Done()

		return nil, ctx.Err()
	}}

	w := httptest.NewRecorder()

	New(client, time.Millisecond).ServeHTTP(w, httptest.NewRequest("GET", "/incidents/x", nil))

	if w.Code != 504 {
		t.Fatalf("code=%d body=%s", w.Code, w.Body)
	}
}
