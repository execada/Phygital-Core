package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/phygitalcore/backend/internal/config"
	"github.com/phygitalcore/backend/internal/mail"
	"github.com/phygitalcore/backend/internal/metrics"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
	"github.com/phygitalcore/backend/internal/store"
)

type Server struct {
	cfg     *config.Config
	store   *store.Store
	tokens  *security.Tokens
	mail    *mail.Brevo
	log     *slog.Logger
	limiter *limiter
	metrics *metrics.Registry
	uploads uploadStorage
	stats   statsCache
}

func New(cfg *config.Config, st *store.Store, tokens *security.Tokens, m *mail.Brevo, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, store: st, tokens: tokens, mail: m, log: log, limiter: newLimiter(), metrics: metrics.New(cfg.MetricsToken)}
	if st != nil {
		s.metrics.SetPoolStats(func() metrics.PoolStats {
			stats := st.DB.Stat()
			return metrics.PoolStats{
				Max:      stats.MaxConns(),
				Total:    stats.TotalConns(),
				Idle:     stats.IdleConns(),
				Acquired: stats.AcquiredConns(),
			}
		})
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	v1 := "/api/v1"

	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /uploads/", s.serveUpload)
	mux.Handle("GET /metrics", s.metrics.Handler())

	// public
	mux.HandleFunc("GET "+v1+"/disciplines", s.handleDisciplines)
	mux.HandleFunc("GET "+v1+"/teams", s.handleListTeams)
	mux.HandleFunc("GET "+v1+"/teams/{id}", s.handleGetTeam)
	mux.HandleFunc("GET "+v1+"/tournaments", s.handleListTournaments)
	mux.HandleFunc("GET "+v1+"/tournaments/{id}", s.handleGetTournament)
	mux.HandleFunc("POST "+v1+"/feedback", s.handleCreateFeedback)

	// auth
	mux.HandleFunc("POST "+v1+"/auth/register", s.handleRegister)
	mux.HandleFunc("POST "+v1+"/auth/login", s.handleLogin)
	mux.HandleFunc("POST "+v1+"/auth/verify-email", s.handleVerifyEmail)
	mux.HandleFunc("POST "+v1+"/auth/resend-code", s.handleResendCode)
	mux.HandleFunc("POST "+v1+"/auth/forgot-password", s.handleForgotPassword)
	mux.HandleFunc("POST "+v1+"/auth/reset-password", s.handleResetPassword)
	mux.HandleFunc("GET "+v1+"/auth/me", s.requireAuth(s.handleMe))
	mux.HandleFunc("PATCH "+v1+"/auth/me", s.requireAuth(s.handleUpdateMe))
	mux.HandleFunc("PUT "+v1+"/auth/me", s.requireAuth(s.handleUpdateMe))
	mux.HandleFunc("POST "+v1+"/auth/change-password", s.requireAuth(s.handleChangePassword))
	mux.HandleFunc("POST "+v1+"/auth/change-email/request", s.requireAuth(s.handleRequestEmailChange))
	mux.HandleFunc("POST "+v1+"/auth/change-email/confirm", s.requireAuth(s.handleConfirmEmailChange))
	mux.HandleFunc("POST "+v1+"/auth/logout", s.requireAuth(s.handleLogout))

	// teams
	mux.HandleFunc("POST "+v1+"/teams", s.requireAuth(s.handleCreateTeam))
	mux.HandleFunc("PUT "+v1+"/teams/{id}", s.requireAuth(s.handleUpdateTeam))
	mux.HandleFunc("PATCH "+v1+"/teams/{id}", s.requireAuth(s.handleUpdateTeam))
	mux.HandleFunc("DELETE "+v1+"/teams/{id}", s.requireAuth(s.handleDeleteTeam))
	mux.HandleFunc("POST "+v1+"/teams/{id}/members", s.requireAuth(s.handleAddMember))
	mux.HandleFunc("DELETE "+v1+"/teams/{id}/members/{userId}", s.requireAuth(s.handleRemoveMember))
	mux.HandleFunc("POST "+v1+"/teams/{id}/captain", s.requireAuth(s.handleAssignCaptain))
	mux.HandleFunc("POST "+v1+"/teams/{id}/leave", s.requireAuth(s.handleLeaveTeam))
	mux.HandleFunc("GET "+v1+"/me/teams", s.requireAuth(s.handleMyTeams))
	mux.HandleFunc("GET "+v1+"/users/search", s.requireAuth(s.handleSearchUsers))

	// invitations
	mux.HandleFunc("POST "+v1+"/teams/{id}/join-requests", s.requireAuth(s.handleCreateJoinRequest))
	mux.HandleFunc("POST "+v1+"/invitations", s.requireAuth(s.handleCreateInvitation))
	mux.HandleFunc("GET "+v1+"/invitations", s.requireAuth(s.handleListInvitations))
	mux.HandleFunc("POST "+v1+"/invitations/{id}/accept", s.requireAuth(s.handleAcceptInvitation))
	mux.HandleFunc("POST "+v1+"/invitations/{id}/decline", s.requireAuth(s.handleDeclineInvitation))
	mux.HandleFunc("PUT "+v1+"/invitations/{id}/status", s.requireAuth(s.handleInvitationStatus))
	mux.HandleFunc("DELETE "+v1+"/invitations/{id}", s.requireAuth(s.handleCancelInvitation))

	// notifications
	mux.HandleFunc("GET "+v1+"/notifications", s.requireAuth(s.handleListNotifications))
	mux.HandleFunc("GET "+v1+"/notifications/unread-count", s.requireAuth(s.handleUnreadCount))
	mux.HandleFunc("POST "+v1+"/notifications/{id}/read", s.requireAuth(s.handleMarkRead))
	mux.HandleFunc("POST "+v1+"/notifications/read-all", s.requireAuth(s.handleMarkAllRead))

	// applications
	mux.HandleFunc("GET "+v1+"/tournament-applications", s.requireAuth(s.handleListApplications))
	mux.HandleFunc("POST "+v1+"/tournament-applications", s.requireAuth(s.handleCreateApplication))
	mux.HandleFunc("PUT "+v1+"/tournament-applications/{id}/status", s.requireAdmin(s.handleApplicationStatus))
	mux.HandleFunc("PATCH "+v1+"/tournament-applications/{id}/status", s.requireAdmin(s.handleApplicationStatus))

	// tournaments admin
	mux.HandleFunc("POST "+v1+"/tournaments", s.requireAdmin(s.handleCreateTournament))
	mux.HandleFunc("PUT "+v1+"/tournaments/{id}", s.requireAdmin(s.handleUpdateTournament))
	mux.HandleFunc("PATCH "+v1+"/tournaments/{id}", s.requireAdmin(s.handleUpdateTournament))
	mux.HandleFunc("DELETE "+v1+"/tournaments/{id}", s.requireAdmin(s.handleDeleteTournament))

	// uploads
	mux.HandleFunc("POST "+v1+"/uploads", s.requireAuth(s.handleUpload))
	mux.HandleFunc("POST "+v1+"/me/avatar", s.requireAuth(s.handleAvatar))

	// admin users
	mux.HandleFunc("GET "+v1+"/admin/users", s.requireAdmin(s.handleAdminListUsers))
	mux.HandleFunc("POST "+v1+"/admin/users", s.requireAdmin(s.handleAdminCreateUser))
	mux.HandleFunc("PATCH "+v1+"/admin/users/{id}", s.requireAdmin(s.handleAdminUpdateUser))
	mux.HandleFunc("POST "+v1+"/admin/users/{id}/reset-password", s.requireAdmin(s.handleAdminResetPassword))
	mux.HandleFunc("DELETE "+v1+"/admin/users/{id}", s.requireAdmin(s.handleAdminDeleteUser))

	// admin teams
	mux.HandleFunc("GET "+v1+"/admin/teams", s.requireAdmin(s.handleAdminListTeams))
	mux.HandleFunc("POST "+v1+"/admin/teams", s.requireAdmin(s.handleAdminCreateTeam))
	mux.HandleFunc("GET "+v1+"/admin/teams/{id}", s.requireAdmin(s.handleGetTeam))
	mux.HandleFunc("PATCH "+v1+"/admin/teams/{id}", s.requireAdmin(s.handleUpdateTeam))
	mux.HandleFunc("PUT "+v1+"/admin/teams/{id}", s.requireAdmin(s.handleUpdateTeam))
	mux.HandleFunc("DELETE "+v1+"/admin/teams/{id}", s.requireAdmin(s.handleDeleteTeam))

	// admin invitations
	mux.HandleFunc("GET "+v1+"/admin/invitations", s.requireAdmin(s.handleAdminListInvitations))

	// admin feedback
	mux.HandleFunc("GET "+v1+"/admin/feedback", s.requireAdmin(s.handleAdminListFeedback))
	mux.HandleFunc("GET "+v1+"/admin/feedback/{id}", s.requireAdmin(s.handleAdminGetFeedback))
	mux.HandleFunc("PUT "+v1+"/admin/feedback/{id}/viewed", s.requireAdmin(s.handleFeedbackViewed))
	mux.HandleFunc("PUT "+v1+"/admin/feedback/{id}/status", s.requireAdmin(s.handleFeedbackStatus))

	// admin applications
	mux.HandleFunc("GET "+v1+"/admin/applications", s.requireAdmin(s.handleAdminListApplications))

	// stats & logs
	mux.HandleFunc("GET "+v1+"/admin/stats", s.requireAdmin(s.handleStats))
	mux.HandleFunc("GET "+v1+"/admin/logs", s.requireAdmin(s.handleLogs))
	mux.HandleFunc("GET "+v1+"/admin-logs", s.requireAdmin(s.handleLogs))

	return s.metrics.Middleware(s.middleware(mux))
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := randomRequestID()
		w.Header().Set("X-Request-Id", reqID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.cors(w, r) {
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "err", rec, "path", r.URL.Path, "request_id", reqID)
				if sw.status == 0 {
					writeError(sw, model.Err(500, "INTERNAL", "Внутренняя ошибка сервера"))
				}
			}
			s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", statusOf(sw), "dur_ms", time.Since(start).Milliseconds(), "request_id", reqID)
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}

func statusOf(w http.ResponseWriter) int {
	if sw, ok := w.(*statusWriter); ok && sw.status != 0 {
		return sw.status
	}
	return 200
}

func (s *Server) cors(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin != "" {
		allowed := false
		for _, o := range s.cfg.CORSOrigins {
			if strings.EqualFold(o, origin) || o == "*" {
				allowed = true
				break
			}
		}
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Request-Id")
			w.Header().Set("Access-Control-Max-Age", "86400")
		}
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

type ctxKey string

const userKey ctxKey = "user"

func (s *Server) currentUser(r *http.Request) *model.UserPrivate {
	u, _ := r.Context().Value(userKey).(*model.UserPrivate)
	return u
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.authenticate(r)
		if err != nil {
			writeError(w, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u := s.currentUser(r)
		if u.Role != model.RoleAdmin {
			writeError(w, model.Err(403, "FORBIDDEN", "Недостаточно прав"))
			return
		}
		next(w, r)
	})
}

func (s *Server) authenticate(r *http.Request) (*model.UserPrivate, error) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return nil, model.Err(401, "UNAUTHORIZED", "Требуется авторизация")
	}
	claims, err := s.tokens.Parse(strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
	if err != nil {
		return nil, model.Err(401, "INVALID_TOKEN", "Токен недействителен или истёк")
	}
	u, err := s.store.GetUserByID(r.Context(), model.ID(claims.Sub))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, model.Err(401, "UNAUTHORIZED", "Пользователь не найден")
		}
		return nil, err
	}
	if u.TokenVersion != claims.Ver {
		return nil, model.Err(401, "SESSION_REVOKED", "Сессия завершена, войдите снова")
	}
	if u.Status != model.UserActive {
		return nil, model.Err(403, "USER_BLOCKED", "Аккаунт заблокирован")
	}
	return u, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var appErr *model.Error
	if errors.As(err, &appErr) {
		body := map[string]any{"message": appErr.Message, "code": appErr.Code}
		if len(appErr.Fields) > 0 {
			body["fields"] = appErr.Fields
		}
		writeJSON(w, appErr.Status, body)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, 404, map[string]any{"message": "Не найдено", "code": "NOT_FOUND"})
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, 409, map[string]any{"message": "Конфликт данных", "code": "CONFLICT"})
	default:
		writeJSON(w, 500, map[string]any{"message": "Внутренняя ошибка сервера", "code": "INTERNAL"})
	}
}

func decode(r *http.Request, dst any) error {
	body := http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return model.Err(400, "EMPTY_BODY", "Пустой запрос")
		}
		return model.Err(400, "INVALID_JSON", "Некорректный JSON")
	}
	return nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, 503, map[string]string{"status": "db_unavailable"})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ready"})
}

func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/uploads/"))
	if name == "" || name == "." || name == ".." {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.cfg.UploadDir, name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	ip = ip.Unmap()
	if len(s.cfg.TrustedProxies) == 0 {
		return ip.String()
	}
	chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		trusted := false
		for _, cidr := range s.cfg.TrustedProxies {
			if cidr.Contains(ip) {
				trusted = true
				break
			}
		}
		if !trusted {
			break
		}
		next, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil || next.Zone() != "" {
			break
		}
		ip = next.Unmap()
	}
	return ip.String()
}

func (s *Server) allow(w http.ResponseWriter, r *http.Request, bucket string, limit int, window time.Duration) bool {
	key := bucket + ":" + s.clientIP(r)
	if !s.limiter.allow(key, limit, window) {
		w.Header().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
		writeError(w, model.Err(429, "TOO_MANY_REQUESTS", "Слишком много запросов, попробуйте позже"))
		return false
	}
	return true
}

type limiter struct {
	mu    sync.Mutex
	m     map[string]*windowState
	sweep time.Time
}

type windowState struct {
	count   int
	expires time.Time
}

func newLimiter() *limiter { return &limiter{m: map[string]*windowState{}} }

func (l *limiter) allow(key string, limit int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.sweep) {
		for k, item := range l.m {
			if !now.Before(item.expires) {
				delete(l.m, k)
			}
		}
		l.sweep = now.Add(time.Minute)
	}
	st, ok := l.m[key]
	if !ok || !now.Before(st.expires) {
		if !ok && len(l.m) >= 100000 {
			return false
		}
		l.m[key] = &windowState{count: 1, expires: now.Add(window)}
		return true
	}
	if st.count >= limit {
		return false
	}
	st.count++
	return true
}

func randomRequestID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}
