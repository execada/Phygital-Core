package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/phygitalcore/backend/internal/mail"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
	"github.com/phygitalcore/backend/internal/store"
)

const codeTTL = 15 * time.Minute

type tokenResponse struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expiresAt"`
	User      *model.User `json:"user"`
}

func (s *Server) issueToken(u *model.UserPrivate) (*tokenResponse, error) {
	token, exp, err := s.tokens.Issue(u.ID, u.Role, u.TokenVersion)
	if err != nil {
		return nil, err
	}
	return &tokenResponse{Token: token, ExpiresAt: exp, User: &u.User}, nil
}

func (s *Server) sendCode(ctx context.Context, email, name, purpose, code string) {
	subject, html, text := mail.CodeEmail(code, purpose)
	if err := s.mail.Send(ctx, email, name, subject, html, text); err != nil {
		s.log.Error("send code email", "err", err, "email", email)
	}
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "register", 5, time.Minute) {
		return
	}
	var in model.RegisterInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Email = strings.ToLower(clean(in.Email))
	fields := map[string]string{}
	in.FirstName = validateName(fields, "firstName", in.FirstName)
	in.LastName = validateName(fields, "lastName", in.LastName)
	if !validEmail(in.Email) {
		fields["email"] = "некорректный email"
	}
	validatePassword(fields, "password", in.Password)
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	if s.cfg.RequireVerify && s.cfg.BrevoAPIKey == "" {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Подтверждение по почте временно недоступно"))
		return
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	u, err := s.store.CreateUser(r.Context(), in.Email, hash, in.FirstName, in.LastName, model.RoleUser, !s.cfg.RequireVerify)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "EMAIL_TAKEN", "Пользователь с таким email уже существует"))
			return
		}
		writeError(w, err)
		return
	}
	s.store.Track(r.Context(), u.ID, "register")
	if s.cfg.RequireVerify {
		delivery := "failed"
		code := security.GenerateCode()
		if err := s.store.IssueCode(r.Context(), u.Email, u.ID, "verify_email", security.HashCode(code), codeTTL); err == nil {
			subject, html, text := mail.CodeEmail(code, "verify_email")
			if err := s.mail.Send(r.Context(), u.Email, u.FirstName, subject, html, text); err == nil {
				delivery = "sent"
			}
		}
		if delivery == "failed" {
			s.log.Error("registration verification delivery failed")
		}
		writeJSON(w, 201, map[string]any{"user": u.User, "requiresVerification": true, "verificationDelivery": delivery})
		return
	}
	resp, err := s.issueToken(u)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"token": resp.Token, "expiresAt": resp.ExpiresAt, "user": u.User, "requiresVerification": false})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "login", 10, time.Minute) {
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.Email))
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeError(w, err)
		return
	}
	if errors.Is(err, store.ErrNotFound) || !security.CheckPassword(u.PasswordHash, in.Password) {
		writeError(w, model.Err(401, "INVALID_CREDENTIALS", "Неверный email или пароль"))
		return
	}
	if u.Status != model.UserActive {
		writeError(w, model.Err(403, "USER_BLOCKED", "Аккаунт заблокирован"))
		return
	}
	if s.cfg.RequireVerify && !u.EmailVerified {
		writeError(w, model.Err(403, "EMAIL_NOT_VERIFIED", "Подтвердите email: введите код из письма"))
		return
	}
	resp, err := s.issueToken(u)
	if err != nil {
		writeError(w, err)
		return
	}
	s.store.Track(r.Context(), u.ID, "login")
	writeJSON(w, 200, resp)
}

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "verify", 10, time.Minute) {
		return
	}
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.Email))
	u, err := s.store.VerifyEmailWithCode(r.Context(), email, clean(in.Code))
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := s.issueToken(u)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, resp)
}

func (s *Server) handleResendCode(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "resend", 3, time.Minute) {
		return
	}
	var in struct {
		Email   string `json:"email"`
		Purpose string `json:"purpose"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.Email))
	purpose := clean(in.Purpose)
	if purpose != "verify_email" && purpose != "reset_password" {
		writeError(w, model.Validation(map[string]string{"purpose": "недопустимое значение"}))
		return
	}
	if s.cfg.BrevoAPIKey == "" {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Отправка писем временно недоступна"))
		return
	}
	if cool, _ := s.store.CodeCooldown(r.Context(), email, purpose, time.Minute); cool {
		writeError(w, model.Err(429, "COOLDOWN", "Код уже отправлен, подождите минуту"))
		return
	}
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err == nil && u.Status == model.UserActive && (purpose != "verify_email" || !u.EmailVerified) {
		code := security.GenerateCode()
		if err := s.store.IssueCode(r.Context(), email, u.ID, purpose, security.HashCode(code), codeTTL); err != nil {
			writeError(w, err)
			return
		}
		go s.sendCode(context.Background(), email, u.FirstName, purpose, code)
	}
	writeJSON(w, 200, map[string]string{"status": "sent"})
}

func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "forgot", 3, time.Minute) {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	if s.cfg.BrevoAPIKey == "" {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Отправка писем временно недоступна"))
		return
	}
	email := strings.ToLower(clean(in.Email))
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err == nil && u.Status == model.UserActive {
		if cool, _ := s.store.CodeCooldown(r.Context(), email, "reset_password", time.Minute); !cool {
			code := security.GenerateCode()
			if err := s.store.IssueCode(r.Context(), email, u.ID, "reset_password", security.HashCode(code), codeTTL); err == nil {
				go s.sendCode(context.Background(), email, u.FirstName, "reset_password", code)
			}
		}
	}
	writeJSON(w, 200, map[string]string{"status": "sent"})
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "reset", 10, time.Minute) {
		return
	}
	var in struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"newPassword"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(clean(in.Email))
	fields := map[string]string{}
	validatePassword(fields, "newPassword", in.NewPassword)
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, model.Err(400, "INVALID_CODE", "Неверный или истёкший код"))
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	hash, err := security.HashPassword(in.NewPassword)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.ResetPasswordWithCode(r.Context(), u.ID, email, clean(in.Code), hash); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.currentUser(r).User)
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in model.ProfilePatch
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	fields := map[string]string{}
	validateProfilePatch(fields, &in)
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	updated, err := s.store.PatchProfile(r.Context(), u.ID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, updated.User)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	if !security.CheckPassword(u.PasswordHash, in.CurrentPassword) {
		writeError(w, model.Err(400, "INVALID_PASSWORD", "Текущий пароль неверен"))
		return
	}
	fields := map[string]string{}
	validatePassword(fields, "newPassword", in.NewPassword)
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	if in.NewPassword == in.CurrentPassword {
		writeError(w, model.Err(400, "SAME_PASSWORD", "Новый пароль совпадает с текущим"))
		return
	}
	hash, err := security.HashPassword(in.NewPassword)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.UpdatePassword(r.Context(), u.ID, hash, false); err != nil {
		writeError(w, err)
		return
	}
	u, _ = s.store.GetUserByID(r.Context(), u.ID)
	resp, err := s.issueToken(u)
	if err != nil {
		writeError(w, err)
		return
	}
	s.log.Info("password changed", "user_id", u.ID)
	writeJSON(w, 200, resp)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if err := s.store.BumpTokenVersion(r.Context(), u.ID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleDisciplines(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"items": s.cfg.Disciplines})
}
