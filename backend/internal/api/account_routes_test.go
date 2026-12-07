package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phygitalcore/backend/internal/config"
)

func TestChangeEmailRequiresAuthentication(t *testing.T) {
	s := New(&config.Config{}, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := s.Handler()
	for _, route := range []string{"request", "confirm"} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-email/"+route, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got %d", route, w.Code)
		}
	}
}

func TestForgotPasswordWithoutMailer(t *testing.T) {
	s := New(&config.Config{}, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", strings.NewReader(`{"email":"player@example.com"}`))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var body struct{ Code string }
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil || w.Code != http.StatusServiceUnavailable || body.Code != "MAIL_UNAVAILABLE" {
		t.Fatalf("want 503 MAIL_UNAVAILABLE, got %d %s (%v)", w.Code, body.Code, err)
	}
}
