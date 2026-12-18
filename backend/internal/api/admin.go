package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/phygitalcore/backend/internal/mail"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
	"github.com/phygitalcore/backend/internal/store"
)

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	res, err := s.store.ListUsers(r.Context(), clean(r.URL.Query().Get("q")), clean(r.URL.Query().Get("role")), page, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in model.AdminUserInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Email = strings.ToLower(clean(in.Email))
	fields := map[string]string{}
	profile := model.ProfileInput{FirstName: in.FirstName, LastName: in.LastName, Phone: in.Phone, Telegram: in.Telegram, BirthDate: in.BirthDate, Bio: in.Bio, Avatar: in.Avatar}
	validateProfile(fields, &profile)
	if !validEmail(in.Email) {
		fields["email"] = "некорректный email"
	}
	if in.Role == "" {
		in.Role = model.RoleUser
	}
	if in.Role != model.RoleUser && in.Role != model.RoleAdmin {
		fields["role"] = "недопустимая роль"
	}
	password := in.Password
	generated := false
	if password == "" {
		if s.cfg.BrevoAPIKey == "" {
			writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Отправка писем временно недоступна"))
			return
		}
		var secret [24]byte
		if _, err := rand.Read(secret[:]); err != nil {
			writeError(w, err)
			return
		}
		password = hex.EncodeToString(secret[:]) // Never disclosed to the owner or administrator.
		generated = true
	} else {
		validatePassword(fields, "password", password)
	}
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		writeError(w, err)
		return
	}
	u, err := s.store.CreateUserWithProfile(r.Context(), in.Email, hash, profile, in.Role, true)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "EMAIL_TAKEN", "Пользователь с таким email уже существует"))
			return
		}
		writeError(w, err)
		return
	}
	delivery := "not_requested"
	if generated {
		delivery = "failed"
		code := security.GenerateCode()
		if err := s.store.IssueCode(r.Context(), u.Email, u.ID, "reset_password", security.HashCode(code), codeTTL); err == nil {
			if s.deliverRecovery(r, u, code) {
				delivery = "sent"
			}
		} else {
			s.log.Error("activation code issuance failed")
		}
	}
	s.audit(r, "user.create", "user", u.ID.String(), map[string]any{"email": u.Email, "role": string(u.Role), "generatedPassword": generated})
	writeJSON(w, 201, map[string]any{"user": u.User, "generatedPassword": generated, "activationDelivery": delivery})
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var in model.AdminUserInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Email = strings.ToLower(clean(in.Email))
	fields := map[string]string{}
	profile := model.ProfileInput{FirstName: in.FirstName, LastName: in.LastName, Phone: in.Phone, Telegram: in.Telegram, BirthDate: in.BirthDate, Bio: in.Bio, Avatar: in.Avatar}
	validateProfile(fields, &profile)
	if !validEmail(in.Email) {
		fields["email"] = "некорректный email"
	}
	if in.Role != model.RoleUser && in.Role != model.RoleAdmin {
		fields["role"] = "недопустимая роль"
	}
	if in.Status != model.UserActive && in.Status != model.UserBlocked {
		fields["status"] = "недопустимый статус"
	}
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	me := s.currentUser(r)
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if target.ID == me.ID && target.Role != in.Role {
		writeError(w, model.Err(403, "CANNOT_CHANGE_OWN_ROLE", "Нельзя изменить собственную роль"))
		return
	}
	if target.ID == me.ID && in.Status != model.UserActive {
		writeError(w, model.Err(403, "CANNOT_BLOCK_SELF", "Нельзя заблокировать собственный аккаунт"))
		return
	}
	updated, err := s.store.AdminUpdateUser(r.Context(), id, profile.FirstName, profile.LastName, in.Email, profile.Phone, profile.Telegram, profile.BirthDate, profile.Bio, profile.Avatar, in.Role, in.Status)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "EMAIL_TAKEN", "Пользователь с таким email уже существует"))
			return
		}
		writeError(w, err)
		return
	}
	s.audit(r, "user.update", "user", id.String(), map[string]any{"email": updated.Email, "role": string(updated.Role), "status": string(updated.Status)})
	writeJSON(w, 200, updated.User)
}

func (s *Server) deliverRecovery(r *http.Request, target *model.UserPrivate, code string) bool {
	subject, html, text := mail.CodeEmail(code, "reset_password")
	if err := s.mail.Send(r.Context(), target.Email, target.FirstName, subject, html, text); err != nil {
		s.log.Error("recovery email delivery failed")
		return false
	}
	return true
}

func (s *Server) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	if target.ID == s.currentUser(r).ID {
		writeError(w, model.Err(403, "CANNOT_RESET_SELF", "Используйте смену пароля в профиле"))
		return
	}
	if s.cfg.BrevoAPIKey == "" {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Отправка писем временно недоступна"))
		return
	}
	cooldown, err := s.store.CodeCooldown(r.Context(), target.Email, "reset_password", time.Minute)
	if err != nil {
		writeError(w, err)
		return
	}
	if cooldown {
		writeError(w, model.Err(429, "COOLDOWN", "Код недавно запрошен, подождите минуту"))
		return
	}
	code := security.GenerateCode()
	if err := s.store.IssueCode(r.Context(), target.Email, target.ID, "reset_password", security.HashCode(code), codeTTL); err != nil {
		writeError(w, err)
		return
	}
	if !s.deliverRecovery(r, target, code) {
		writeError(w, model.Err(503, "MAIL_UNAVAILABLE", "Не удалось отправить письмо. Попробуйте позже"))
		return
	}
	s.audit(r, "user.password.reset.request", "user", id.String(), nil)
	writeJSON(w, 200, map[string]string{"status": "sent"})
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	me := s.currentUser(r)
	if id == me.ID {
		writeError(w, model.Err(403, "CANNOT_DELETE_SELF", "Нельзя удалить собственный аккаунт"))
		return
	}
	if err := s.store.DeleteNonCaptain(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "user.delete", "user", id.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminCreateTeam(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string     `json:"name"`
		Discipline string     `json:"discipline"`
		MemberIDs  []model.ID `json:"memberIds"`
		CaptainID  model.ID   `json:"captainId"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Name = clean(in.Name)
	in.Discipline = clean(in.Discipline)
	fields := map[string]string{}
	if n := len([]rune(in.Name)); n < 2 || n > 100 {
		fields["name"] = "от 2 до 100 символов"
	}
	if !s.cfg.AllowedDiscipline(in.Discipline) {
		fields["discipline"] = "недопустимая дисциплина"
	}
	if in.CaptainID == 0 {
		fields["captainId"] = "выберите капитана"
	}
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	captain, err := s.store.GetUserByID(r.Context(), in.CaptainID)
	if err != nil {
		writeError(w, model.Err(422, "CAPTAIN_NOT_FOUND", "Капитан не найден"))
		return
	}
	if captain.Role == model.RoleAdmin {
		writeError(w, model.Err(409, "ADMIN_CANNOT_JOIN", "Администратор не может состоять в игровом составе"))
		return
	}
	t, err := s.store.CreateTeamWithMembers(r.Context(), in.Name, in.Discipline, in.CaptainID, in.MemberIDs)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "MEMBER_CONFLICT", "Участники команды не должны повторяться"))
			return
		}
		writeError(w, err)
		return
	}
	s.audit(r, "team.create", "team", t.ID.String(), map[string]any{"name": t.Name, "discipline": t.Discipline, "captainId": in.CaptainID.String()})
	writeJSON(w, 201, t)
}

func (s *Server) handleAdminListTeams(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	res, err := s.store.ListTeams(r.Context(), clean(r.URL.Query().Get("discipline")), clean(r.URL.Query().Get("q")), page, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	period := clean(r.URL.Query().Get("period"))
	if period == "" {
		period = "30d"
	}
	from, to, err := periodRange(period, r.URL.Query().Get("from"), r.URL.Query().Get("to"), s.cfg.Location)
	if err != nil {
		writeError(w, model.Validation(map[string]string{"period": "недопустимый период"}))
		return
	}
	st, err := s.dashboardStats(r.Context(), period, from, to)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, st)
}

func periodRange(period, fromS, toS string, loc *time.Location) (time.Time, time.Time, error) {
	now := time.Now().In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	switch period {
	case "today":
		return day, day.AddDate(0, 0, 1), nil
	case "7d":
		return day.AddDate(0, 0, -6), day.AddDate(0, 0, 1), nil
	case "30d":
		return day.AddDate(0, 0, -29), day.AddDate(0, 0, 1), nil
	case "month":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc), day.AddDate(0, 0, 1), nil
	case "year":
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc), day.AddDate(0, 0, 1), nil
	case "custom":
		f, err := time.ParseInLocation("2006-01-02", fromS, loc)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		t, err := time.ParseInLocation("2006-01-02", toS, loc)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if t.Before(f) || t.After(f.AddDate(1, 0, 0)) {
			return time.Time{}, time.Time{}, errors.New("invalid range")
		}
		return f, t.AddDate(0, 0, 1), nil
	default:
		return time.Time{}, time.Time{}, errors.New("unknown period")
	}
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	q := r.URL.Query()
	res, err := s.store.ListLogs(r.Context(), clean(q.Get("q")), clean(q.Get("action")), clean(q.Get("entityType")), page, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}
