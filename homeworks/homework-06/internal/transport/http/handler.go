package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"homework06/internal/contract"
	"homework06/internal/requestid"
)

type Client interface {
	Create(context.Context, string, string) (*contract.Incident, error)
	Get(context.Context, string) (*contract.Incident, error)
	Assign(context.Context, string, string) (*contract.Incident, error)
	ChangeStatus(context.Context, string, string) (*contract.Incident, error)
}

type handler struct {
	client  Client
	timeout time.Duration
}

func New(client Client, unaryTimeout time.Duration) http.Handler {
	h := &handler{client: client, timeout: unaryTimeout}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /incidents", h.create)
	mux.HandleFunc("GET /incidents/{id}", h.get)
	mux.HandleFunc("PUT /incidents/{id}/assignee", h.assign)
	mux.HandleFunc("PUT /incidents/{id}/status", h.status)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = rand.Text()
		}

		w.Header().Set("X-Request-ID", id)
		start := time.Now()

		mux.ServeHTTP(w, r.WithContext(requestid.WithContext(r.Context(), id)))

		slog.Info("http request", "request_id", id, "method", r.Method, "path", r.URL.Path, "duration", time.Since(start))
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)

	var raw json.RawMessage

	if err := dec.Decode(&raw); err != nil {
		return &contract.Error{Code: "InvalidArgument", Message: "invalid json"}
	}

	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return &contract.Error{Code: "InvalidArgument", Message: "expected json object"}
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return &contract.Error{Code: "InvalidArgument", Message: "invalid json fields"}
	}

	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return &contract.Error{Code: "InvalidArgument", Message: "expected one json object"}
	}

	return nil
}

func publicError(err error) (int, string) {
	var e *contract.Error

	if errors.As(err, &e) {
		switch e.Code {
		case "InvalidArgument":
			return 400, e.Message
		case "NotFound":
			return 404, e.Message
		case "FailedPrecondition":
			return 409, e.Message
		case "Unavailable":
			return 503, e.Message
		case "DeadlineExceeded":
			return 504, e.Message
		}
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return 504, "request timeout"
	}

	return 500, "internal server error"
}

func writeJSON(w http.ResponseWriter, r *http.Request, code int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		code = 500
		data, _ = json.Marshal(map[string]string{"error": "internal server error"})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if _, err := w.Write(append(data, '\n')); err != nil {
		slog.Debug("write response", "error", err)
	}
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	code, message := publicError(err)
	if code == 500 {
		slog.Error("backend request failed", "request_id", requestid.FromContext(r.Context()), "error", err)
	}

	writeJSON(w, r, code, map[string]string{"error": message, "request_id": requestid.FromContext(r.Context())})
}

func (h *handler) unary(
	w http.ResponseWriter,
	r *http.Request,
	code int,
	call func(context.Context) (*contract.Incident, error),
) {
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	state, err := call(ctx)
	if err != nil {
		fail(w, r, err)

		return
	}

	if state == nil {
		fail(w, r, errors.New("nil backend response"))

		return
	}

	writeJSON(w, r, code, state)
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title   string `json:"title"`
		Service string `json:"service"`
	}

	if err := readJSON(w, r, &body); err != nil {
		fail(w, r, err)

		return
	}

	h.unary(w, r, 201, func(ctx context.Context) (*contract.Incident, error) {
		return h.client.Create(ctx, body.Title, body.Service)
	})
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	h.unary(w, r, 200, func(ctx context.Context) (*contract.Incident, error) {
		return h.client.Get(ctx, r.PathValue("id"))
	})
}

func (h *handler) assign(w http.ResponseWriter, r *http.Request) {
	var body struct {
		User string `json:"user"`
	}

	if err := readJSON(w, r, &body); err != nil {
		fail(w, r, err)

		return
	}

	h.unary(w, r, 200, func(ctx context.Context) (*contract.Incident, error) {
		return h.client.Assign(ctx, r.PathValue("id"), body.User)
	})
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status string `json:"status"`
	}

	if err := readJSON(w, r, &body); err != nil {
		fail(w, r, err)

		return
	}

	h.unary(w, r, 200, func(ctx context.Context) (*contract.Incident, error) {
		return h.client.ChangeStatus(ctx, r.PathValue("id"), body.Status)
	})
}
