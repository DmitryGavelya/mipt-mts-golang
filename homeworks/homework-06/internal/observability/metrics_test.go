//go:build observability

package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestHTTPAndGRPCMetrics(t *testing.T) {
	metrics := NewMetrics()
	handler := metrics.HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	req := httptest.NewRequest("POST", "/incidents", nil)
	req.Pattern = "POST /incidents"

	handler.ServeHTTP(httptest.NewRecorder(), req)

	interceptor := metrics.UnaryServer()
	_, err := interceptor(
		context.Background(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: "/incident.v1.IncidentService/GetIncident"},
		func(context.Context, any) (any, error) {
			return nil, status.Error(codes.NotFound, "missing")
		},
	)
	if status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()

	for _, expected := range []string{
		`incident_requests_total{code="Created",method="POST /incidents",transport="http"} 1`,
		`incident_requests_total{code="NotFound",method="/incident.v1.IncidentService/GetIncident",transport="grpc"} 1`,
		"incident_request_duration_seconds",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("метрика %q отсутствует:\n%s", expected, body)
		}
	}
}
