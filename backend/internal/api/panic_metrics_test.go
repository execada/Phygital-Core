package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phygitalcore/backend/internal/config"
)

func TestPanicRecordsFinalStatusOnce(t *testing.T) {
	s := New(&config.Config{MetricsToken: "fixture-token"}, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /panic-test", func(http.ResponseWriter, *http.Request) { panic("fixture") })
	w := httptest.NewRecorder()
	s.metrics.Middleware(s.middleware(mux)).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic-test", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", w.Code)
	}
	m := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer fixture-token")
	s.metrics.Handler().ServeHTTP(m, req)
	for _, line := range []string{
		"phygital_http_inflight_requests 0\n",
		`phygital_http_request_duration_seconds_count{route="/panic-test"} 1`,
		`phygital_http_requests_total{method="GET",route="/panic-test",status="500"} 1`,
	} {
		if !strings.Contains(m.Body.String(), line) {
			t.Errorf("missing %q", line)
		}
	}
}
