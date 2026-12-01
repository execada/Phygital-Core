package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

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
		code := security.GenerateCode()
		if err := s.store.IssueCode(r.Context(), u.Email, u.ID, "verify_email", security.HashCode(code), codeTTL); err != nil {
			writeError(w, err)
			return
		}
		go s.sendCode(context.Background(), u.Email, u.FirstName, "verify_email", code)
		writeJSON(w, 201, map[string]any{"user": u.User, "requiresVerification": true})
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
	if err != nil || !security.CheckPassword(u.PasswordHash, in.Password) {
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
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		writeError(w, model.Err(400, "INVALID_CODE", "Неверный или истёкший код"))
		return
	}
	if err := s.checkCode(r.Context(), email, "verify_email", in.Code); err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.SetEmailVerified(r.Context(), u.ID); err != nil {
		writeError(w, err)
		return
	}
	u, _ = s.store.GetUserByID(r.Context(), u.ID)
	resp, err := s.issueToken(u)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, resp)
}

func (s *Server) checkCode(ctx context.Context, email, purpose, code string) error {
	c, err := s.store.ActiveCode(ctx, email, purpose)
	if err != nil {
		return model.Err(400, "INVALID_CODE", "Неверный или истёкший код")
	}
	if time.Now().After(c.ExpiresAt) {
		return model.Err(400, "CODE_EXPIRED", "Код истёк, запросите новый")
	}
	if c.Attempts >= 5 {
		return model.Err(429, "TOO_MANY_ATTEMPTS", "Слишком много попыток, запросите новый код")
	}
	if !security.CheckCode(c.Hash, clean(code)) {
		_ = s.store.BumpCodeAttempts(ctx, c.ID)
		return model.Err(400, "INVALID_CODE", "Неверный код")
	}
	return s.store.ConsumeCode(ctx, c.ID)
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
	if cool, _ := s.store.CodeCooldown(r.Context(), email, purpose, time.Minute); cool {
		writeError(w, model.Err(429, "COOLDOWN", "Код уже отправлен, подождите минуту"))
		return
	}
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err == nil {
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
	email := strings.ToLower(clean(in.Email))
	u, err := s.store.GetUserByEmail(r.Context(), email)
	if err == nil {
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
	if err != nil {
		writeError(w, model.Err(400, "INVALID_CODE", "Неверный или истёкший код"))
		return
	}
	if err := s.checkCode(r.Context(), email, "reset_password", in.Code); err != nil {
		writeError(w, err)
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
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.currentUser(r).User)
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in model.ProfileInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	fields := map[string]string{}
	validateProfile(fields, &in)
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	updated, err := s.store.UpdateProfile(r.Context(), u.ID, in.FirstName, in.LastName, in.Phone, in.Telegram, in.BirthDate, in.Bio, in.Avatar)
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

var _ = utf8.RuneCountInString
var _ = slog.LevelInfo
