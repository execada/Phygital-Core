package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func scrape(t *testing.T, m *Registry) string {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	recorder := httptest.NewRecorder()
	m.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", recorder.Code)
	}
	return recorder.Body.String()
}

func TestMiddlewareRecordsRequestsByPattern(t *testing.T) {
	registry := New("")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("POST /api/fail", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	handler := registry.Middleware(mux)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/items/42", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/fail", nil))

	body := scrape(t, registry)
	for _, want := range []string{
		`phygital_http_requests_total{method="GET",route="/api/items/{id}",status="200"} 1`,
		`phygital_http_requests_total{method="POST",route="/api/fail",status="500"} 1`,
		`phygital_http_request_duration_seconds_count{route="/api/items/{id}"} 1`,
		`phygital_http_inflight_requests 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q\n%s", want, body)
		}
	}
}

func TestPoolStatsExposed(t *testing.T) {
	registry := New("")
	registry.SetPoolStats(func() PoolStats {
		return PoolStats{Max: 10, Total: 4, Idle: 3, Acquired: 1}
	})
	body := scrape(t, registry)
	for _, want := range []string{
		`phygital_db_pool_connections{state="max"} 10`,
		`phygital_db_pool_connections{state="total"} 4`,
		`phygital_db_pool_connections{state="idle"} 3`,
		`phygital_db_pool_connections{state="acquired"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
}

func TestHandlerRequiresToken(t *testing.T) {
	registry := New("s3cret")
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "10.1.2.3:4444"
	recorder := httptest.NewRecorder()
	registry.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("without token status = %d, want 404", recorder.Code)
	}

	authorized := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	authorized.RemoteAddr = "10.1.2.3:4444"
	authorized.Header.Set("Authorization", "Bearer s3cret")
	recorder = httptest.NewRecorder()
	registry.Handler().ServeHTTP(recorder, authorized)
	if recorder.Code != http.StatusOK {
		t.Fatalf("with token status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "phygital_process_uptime_seconds") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestHandlerLoopbackOnlyWithoutToken(t *testing.T) {
	registry := New("")
	external := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	external.RemoteAddr = "203.0.113.7:5555"
	recorder := httptest.NewRecorder()
	registry.Handler().ServeHTTP(recorder, external)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("external status = %d, want 404", recorder.Code)
	}

	local := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	local.RemoteAddr = "127.0.0.1:5555"
	recorder = httptest.NewRecorder()
	registry.Handler().ServeHTTP(recorder, local)
	if recorder.Code != http.StatusOK {
		t.Fatalf("loopback status = %d, want 200", recorder.Code)
	}
}
