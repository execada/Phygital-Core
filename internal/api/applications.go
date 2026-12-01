package api

import (
	"net/http"
	"strings"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Server) handleListApplications(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	page, limit := pageParams(r)
	q := r.URL.Query()
	var tournamentID, teamID model.ID
	if v := clean(q.Get("tournamentId")); v != "" {
		tournamentID, _ = parseID(v)
	}
	if v := clean(q.Get("teamId")); v != "" {
		teamID, _ = parseID(v)
	}
	captainOf := u.ID
	if u.Role == model.RoleAdmin {
		captainOf = 0
	}
	res, err := s.store.ListApplications(r.Context(), tournamentID, teamID, clean(q.Get("status")), clean(q.Get("q")), page, limit, captainOf)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAdminListApplications(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	q := r.URL.Query()
	var tournamentID, teamID model.ID
	if v := clean(q.Get("tournamentId")); v != "" {
		tournamentID, _ = parseID(v)
	}
	if v := clean(q.Get("teamId")); v != "" {
		teamID, _ = parseID(v)
	}
	res, err := s.store.ListApplications(r.Context(), tournamentID, teamID, clean(q.Get("status")), clean(q.Get("q")), page, limit, 0)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleCreateApplication(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in struct {
		TeamID         model.ID `json:"teamId"`
		TournamentID   model.ID `json:"tournamentId"`
		AdditionalInfo string   `json:"additionalInfo"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.AdditionalInfo = clean(in.AdditionalInfo)
	fields := map[string]string{}
	if in.TeamID == 0 {
		fields["teamId"] = "выберите команду"
	}
	if in.TournamentID == 0 {
		fields["tournamentId"] = "выберите турнир"
	}
	if len([]rune(in.AdditionalInfo)) > 500 {
		fields["additionalInfo"] = "не более 500 символов"
	}
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	app, err := s.store.CreateApplication(r.Context(), in.TeamID, in.TournamentID, u.ID, in.AdditionalInfo)
	if err != nil {
		writeError(w, err)
		return
	}
	s.store.Track(r.Context(), u.ID, "application_create")
	writeJSON(w, 201, app)
}

func (s *Server) handleApplicationStatus(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	status := model.ApplicationStatus(strings.ToUpper(clean(in.Status)))
	if status != model.ApplicationApproved && status != model.ApplicationRejected {
		writeError(w, model.Validation(map[string]string{"status": "допустимо APPROVED или REJECTED"}))
		return
	}
	app, err := s.store.UpdateApplicationStatus(r.Context(), id, status)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "application."+strings.ToLower(string(status)), "application", id.String(), map[string]any{"teamId": app.TeamID.String(), "tournamentId": app.TournamentID.String()})
	writeJSON(w, 200, app)
}
