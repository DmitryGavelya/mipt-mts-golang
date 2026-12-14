package observability

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func NewMetrics() *Metrics {
	labels := []string{"transport", "method", "code"}
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "incident_requests_total",
			Help: "Number of completed incident requests.",
		}, labels),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "incident_request_duration_seconds",
			Help: "Duration of completed incident requests in seconds.",
		}, labels),
	}
	m.registry.MustRegister(m.requests, m.duration)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) observe(transport, method, code string, duration time.Duration) {
	m.requests.WithLabelValues(transport, method, code).Inc()
	m.duration.WithLabelValues(transport, method, code).Observe(duration.Seconds())
}

type responseWriter struct {
	http.ResponseWriter
	code int
}

func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseWriter) WriteHeader(code int) {
	if w.code == 0 && code >= 200 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (m *Metrics) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		response := &responseWriter{ResponseWriter: w}
		next.ServeHTTP(response, r)

		code := response.code
		if code == 0 {
			code = http.StatusOK
		}
		method := r.Method
		if r.Pattern != "" && r.Pattern != "/" {
			method = r.Pattern
		}
		elapsed := time.Since(start)
		m.observe("http", method, http.StatusText(code), elapsed)
		slog.InfoContext(r.Context(), "http request completed", "request_id", w.Header().Get("X-Request-ID"), "method", method, "code", code, "duration", elapsed)
	})
}

func (m *Metrics) UnaryServer() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handle grpc.UnaryHandler) (any, error) {
		start := time.Now()
		response, err := handle(ctx, req)
		m.observe("grpc", info.FullMethod, status.Code(err).String(), time.Since(start))
		return response, err
	}
}
