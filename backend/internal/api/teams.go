package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/store"
)

func pageParams(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

func (s *Server) audit(r *http.Request, action, entityType, entityID string, details map[string]any) {
	u := s.currentUser(r)
	if err := s.store.InsertLog(r.Context(), u, action, entityType, entityID, details, s.clientIP(r)); err != nil {
		s.log.Error("write admin log", "err", err, "action", action)
	}
}

func (s *Server) handleListTeams(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	res, err := s.store.ListTeams(r.Context(), clean(r.URL.Query().Get("discipline")), clean(r.URL.Query().Get("q")), page, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleGetTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	t, err := s.store.GetTeam(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleMyTeams(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	teams, err := s.store.TeamsOfUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": teams})
}

func (s *Server) handleCreateTeam(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u.Role == model.RoleAdmin {
		writeError(w, model.Err(403, "ADMIN_CANNOT_JOIN", "Администратор не может состоять в игровом составе"))
		return
	}
	var in struct {
		Name       string `json:"name"`
		Discipline string `json:"discipline"`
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
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	t, err := s.store.CreateTeam(r.Context(), in.Name, in.Discipline, u.ID)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "DISCIPLINE_CONFLICT", "Вы уже состоите в команде по этой дисциплине"))
			return
		}
		writeError(w, err)
		return
	}
	s.store.Track(r.Context(), u.ID, "team_create")
	writeJSON(w, 201, t)
}

func (s *Server) canManageTeam(r *http.Request, teamID model.ID) (bool, error) {
	u := s.currentUser(r)
	if u.Role == model.RoleAdmin {
		return true, nil
	}
	ok, err := s.store.IsCaptain(r.Context(), teamID, u.ID)
	if err != nil {
		return false, err
	}
	return ok, nil
}

func (s *Server) handleUpdateTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	ok, err := s.canManageTeam(r, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, model.Err(403, "NOT_TEAM_CAPTAIN", "Управлять командой может только капитан"))
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Name = clean(in.Name)
	if n := len([]rune(in.Name)); n < 2 || n > 100 {
		writeError(w, model.Validation(map[string]string{"name": "от 2 до 100 символов"}))
		return
	}
	t, err := s.store.UpdateTeamName(r.Context(), id, in.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	if s.currentUser(r).Role == model.RoleAdmin {
		s.audit(r, "team.update", "team", id.String(), map[string]any{"name": in.Name})
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleDeleteTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	u := s.currentUser(r)
	if u.Role != model.RoleAdmin {
		writeError(w, model.Err(403, "FORBIDDEN", "Удалить команду может только администратор"))
		return
	}
	if err := s.store.DeleteTeam(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "team.delete", "team", id.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAddMember(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	ok, err := s.canManageTeam(r, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, model.Err(403, "NOT_TEAM_CAPTAIN", "Добавлять участников может только капитан"))
		return
	}
	var in struct {
		UserID model.ID `json:"userId"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	target, err := s.store.GetUserByID(r.Context(), in.UserID)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if target.Role == model.RoleAdmin {
		writeError(w, model.Err(409, "ADMIN_CANNOT_JOIN", "Администратор не может состоять в игровом составе"))
		return
	}
	if target.Status != model.UserActive {
		writeError(w, model.Err(409, "USER_BLOCKED", "Пользователь заблокирован"))
		return
	}
	if err := s.store.AddMember(r.Context(), id, in.UserID); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "MEMBER_CONFLICT", "Пользователь уже состоит в этой команде или в команде по этой дисциплине"))
			return
		}
		writeError(w, err)
		return
	}
	if s.currentUser(r).Role == model.RoleAdmin {
		s.audit(r, "team.member.add", "team", id.String(), map[string]any{"userId": in.UserID.String()})
	}
	t, err := s.store.GetTeam(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	userID, err := parseIDParam(r, "userId")
	if err != nil {
		writeError(w, err)
		return
	}
	ok, err := s.canManageTeam(r, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, model.Err(403, "NOT_TEAM_CAPTAIN", "Удалять участников может только капитан"))
		return
	}
	if err := s.store.RemoveMember(r.Context(), id, userID); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, model.Err(409, "CAPTAIN_CANNOT_BE_REMOVED", "Сначала назначьте нового капитана"))
			return
		}
		writeError(w, err)
		return
	}
	if s.currentUser(r).Role == model.RoleAdmin {
		s.audit(r, "team.member.remove", "team", id.String(), map[string]any{"userId": userID.String()})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAssignCaptain(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	ok, err := s.canManageTeam(r, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, model.Err(403, "NOT_TEAM_CAPTAIN", "Назначить капитана может только текущий капитан"))
		return
	}
	var in struct {
		UserID model.ID `json:"userId"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	target, err := s.store.GetUserByID(r.Context(), in.UserID)
	if err != nil {
		writeError(w, model.Err(404, "NOT_MEMBER", "Пользователь не найден"))
		return
	}
	if target.Role == model.RoleAdmin || target.Status != model.UserActive {
		writeError(w, model.Err(409, "INVALID_CAPTAIN", "Капитаном может быть только активный пользователь без роли администратора"))
		return
	}
	t, err := s.store.AssignCaptain(r.Context(), id, in.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, model.Err(404, "NOT_MEMBER", "Пользователь не состоит в команде"))
			return
		}
		writeError(w, err)
		return
	}
	if s.currentUser(r).Role == model.RoleAdmin {
		s.audit(r, "team.captain.assign", "team", id.String(), map[string]any{"userId": in.UserID.String()})
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleLeaveTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	u := s.currentUser(r)
	deleted, err := s.store.LeaveTeam(r.Context(), id, u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	if s.currentUser(r).Role == model.RoleAdmin {
		s.audit(r, "team.leave", "team", id.String(), map[string]any{"deleted": deleted})
	}
	writeJSON(w, 200, map[string]any{"deleted": deleted})
}

var _ = strings.TrimSpace
var _ = time.Now
