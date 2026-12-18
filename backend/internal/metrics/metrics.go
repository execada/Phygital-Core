// Package metrics публикует метрики в формате Prometheus text 0.0.4 без внешних зависимостей.
package metrics

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PoolStats — состояние пула соединений PostgreSQL.
type PoolStats struct {
	Max      int32
	Total    int32
	Idle     int32
	Acquired int32
}

type requestKey struct {
	method, route, status string
}

type histogram struct {
	counts []uint64
	sum    float64
	total  uint64
}

// Registry собирает HTTP-метрики и отдаёт их на /metrics.
type Registry struct {
	mu        sync.Mutex
	start     time.Time
	inflight  atomic.Int64
	requests  map[requestKey]uint64
	durations map[string]*histogram
	buckets   []float64
	pool      func() PoolStats
	token     string
}

// New создаёт реестр. Непустой token требует Bearer-токен на /metrics;
// без токена метрики доступны только с loopback-адреса.
func New(token string) *Registry {
	return &Registry{
		start:     time.Now(),
		requests:  make(map[requestKey]uint64),
		durations: make(map[string]*histogram),
		buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		token:     token,
	}
}

// SetPoolStats подключает источник статистики пула БД.
func (m *Registry) SetPoolStats(fn func() PoolStats) { m.pool = fn }

// Middleware записывает запросы по шаблону маршрута (r.Pattern), а не по сырому URL.
func (m *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		started := time.Now()
		m.inflight.Add(1)
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			m.inflight.Add(-1)

			// r.Pattern содержит метод ("GET /api/teams/{id}") — в метку берём только шаблон пути.
			route := r.Pattern
			if _, pattern, ok := strings.Cut(route, " "); ok {
				route = pattern
			}
			if route == "" {
				route = "other"
			}
			m.observe(r.Method, route, recorder.status, time.Since(started).Seconds())
		}()
		next.ServeHTTP(recorder, r)
	})
}

func (m *Registry) observe(method, route string, status int, seconds float64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests[requestKey{method, route, strconv.Itoa(status)}]++

	h := m.durations[route]
	if h == nil {
		h = &histogram{counts: make([]uint64, len(m.buckets))}
		m.durations[route] = h
	}
	h.total++
	h.sum += seconds
	for index, bound := range m.buckets {
		if seconds <= bound {
			h.counts[index]++
		}
	}
}

// Handler отдаёт экспозицию Prometheus.
func (m *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.authorized(r) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(m.render()))
	})
}

func (m *Registry) authorized(r *http.Request) bool {
	if m.token == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		return ip != nil && ip.IsLoopback()
	}
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if got == "" {
		got = r.Header.Get("X-Metrics-Token")
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(m.token)) == 1
}

func (m *Registry) render() string {
	m.mu.Lock()
	requests := make(map[requestKey]uint64, len(m.requests))
	for key, value := range m.requests {
		requests[key] = value
	}
	durations := make(map[string]histogram, len(m.durations))
	for route, value := range m.durations {
		copied := histogram{counts: append([]uint64(nil), value.counts...), sum: value.sum, total: value.total}
		durations[route] = copied
	}
	m.mu.Unlock()

	pool := PoolStats{}
	if m.pool != nil {
		pool = m.pool()
	}

	var b strings.Builder
	b.WriteString("# HELP phygital_http_requests_total Всего HTTP-запросов.\n")
	b.WriteString("# TYPE phygital_http_requests_total counter\n")
	keys := make([]requestKey, 0, len(requests))
	for key := range requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})
	for _, key := range keys {
		fmt.Fprintf(&b, "phygital_http_requests_total{method=%q,route=%q,status=%q} %d\n",
			key.method, key.route, key.status, requests[key])
	}

	b.WriteString("# HELP phygital_http_request_duration_seconds Длительность HTTP-запросов.\n")
	b.WriteString("# TYPE phygital_http_request_duration_seconds histogram\n")
	routes := make([]string, 0, len(durations))
	for route := range durations {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for _, route := range routes {
		h := durations[route]
		for index, bound := range m.buckets {
			fmt.Fprintf(&b, "phygital_http_request_duration_seconds_bucket{route=%q,le=%q} %d\n",
				route, strconv.FormatFloat(bound, 'g', -1, 64), h.counts[index])
		}
		fmt.Fprintf(&b, "phygital_http_request_duration_seconds_bucket{route=%q,le=\"+Inf\"} %d\n", route, h.total)
		fmt.Fprintf(&b, "phygital_http_request_duration_seconds_sum{route=%q} %g\n", route, h.sum)
		fmt.Fprintf(&b, "phygital_http_request_duration_seconds_count{route=%q} %d\n", route, h.total)
	}

	b.WriteString("# HELP phygital_http_inflight_requests Запросы в обработке.\n")
	b.WriteString("# TYPE phygital_http_inflight_requests gauge\n")
	fmt.Fprintf(&b, "phygital_http_inflight_requests %d\n", m.inflight.Load())

	b.WriteString("# HELP phygital_process_uptime_seconds Время работы процесса.\n")
	b.WriteString("# TYPE phygital_process_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "phygital_process_uptime_seconds %g\n", time.Since(m.start).Seconds())

	b.WriteString("# HELP phygital_db_pool_connections Соединения пула PostgreSQL.\n")
	b.WriteString("# TYPE phygital_db_pool_connections gauge\n")
	fmt.Fprintf(&b, "phygital_db_pool_connections{state=\"max\"} %d\n", pool.Max)
	fmt.Fprintf(&b, "phygital_db_pool_connections{state=\"total\"} %d\n", pool.Total)
	fmt.Fprintf(&b, "phygital_db_pool_connections{state=\"idle\"} %d\n", pool.Idle)
	fmt.Fprintf(&b, "phygital_db_pool_connections{state=\"acquired\"} %d\n", pool.Acquired)
	return b.String()
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

// Flush пробрасывает http.Flusher, чтобы не ломать стриминг ответов.
func (w *statusRecorder) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
