package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/phygitalcore/backend/internal/mail"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
	"github.com/phygitalcore/backend/internal/store"
)

func (s *Server) emailChangeAllowed(w http.ResponseWriter, u *model.UserPrivate, email string) bool {
	// The installer bootstraps this address again on restart if it is missing.
	if u.Role == model.RoleAdmin && strings.EqualFold(u.Email, s.cfg.AdminEmail) {
		writeError(w, model.Err(403, "BOOTSTRAP_EMAIL", "Адрес начального администратора задаётся конфигурацией сервера"))
		return false
	}
	if !validEmail(email) {
		writeError(w, model.Validation(map[string]string{"newEmail": "некорректный email"}))
		return false
	}
	if strings.EqualFold(email, u.Email) {
		writeError(w, model.Err(400, "SAME_EMAIL", "Новый email совпадает с текущим"))
		return false
	}
	return true
}

func (s *Server) handleRequestEmailChange(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "change-email", 3, time.Minute) {
		return
	}
	u := s.currentUser(r)
	var in model.EmailChangeRequest
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.NewEmail))
	if !s.emailChangeAllowed(w, u, email) {
		return
	}
	if !security.CheckPassword(u.PasswordHash, in.CurrentPassword) {
		writeError(w, model.Err(400, "INVALID_PASSWORD", "Текущий пароль неверен"))
		return
	}
	if s.cfg.BrevoAPIKey == "" {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Отправка писем временно недоступна"))
		return
	}
	code := security.GenerateCode()
	if err := s.store.RequestEmailChange(r.Context(), u, email, security.HashCode(code), codeTTL); err != nil {
		writeError(w, err)
		return
	}
	subject, html, text := mail.CodeEmail(code, "change_email")
	if err := s.mail.Send(r.Context(), email, u.FirstName, subject, html, text); err != nil {
		s.log.Warn("email change: mail delivery request failed", "user_id", u.ID)
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Не удалось отправить письмо, попробуйте позже"))
		return
	}
	writeJSON(w, 200, map[string]string{"status": "sent"})
}

func (s *Server) handleConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "confirm-email", 10, time.Minute) {
		return
	}
	u := s.currentUser(r)
	var in model.EmailChangeConfirm
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.NewEmail))
	if !s.emailChangeAllowed(w, u, email) {
		return
	}
	updated, err := s.store.ConfirmEmailChange(r.Context(), u, email, clean(in.Code))
	if errors.Is(err, store.ErrConflict) {
		err = model.Err(409, "EMAIL_TAKEN", "Пользователь с таким email уже существует")
	}
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := s.issueToken(updated)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, resp)
}
