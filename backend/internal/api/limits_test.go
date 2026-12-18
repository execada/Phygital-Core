package api

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/phygitalcore/backend/internal/config"
)

func TestClientIPTrustBoundary(t *testing.T) {
	s := &Server{cfg: &config.Config{}}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Header.Set("X-Forwarded-For", "192.0.2.1, 192.0.2.2, ::1")
	if got := s.clientIP(req); got != "127.0.0.1" {
		t.Errorf("untrusted peer: %s", got)
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128")
	t.Setenv("DATABASE_URL", "unused")
	t.Setenv("JWT_SECRET", "test-only-credential-with-32-characters")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s.cfg = cfg
	if got := s.clientIP(req); got != "192.0.2.2" {
		t.Errorf("proxy chain: %s", got)
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "bad")
	if _, err = config.Load(); err == nil {
		t.Error("invalid proxy accepted")
	}
}

func TestLimiterExpiresInactiveEntries(t *testing.T) {
	l := newLimiter()
	l.allow("old", 1, time.Minute)
	l.m["old"].expires = time.Now().Add(-time.Second)
	l.sweep = time.Time{} // Simulate the next periodic sweep.
	if !l.allow("new", 1, time.Minute) || l.allow("new", 1, time.Minute) {
		t.Fatal("limit not applied")
	}
	if len(l.m) != 1 {
		t.Error("expired key kept")
	}
}
