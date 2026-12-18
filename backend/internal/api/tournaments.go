package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Server) validateTournament(in *model.TournamentInput) map[string]string {
	fields := map[string]string{}
	in.Name = clean(in.Name)
	in.Discipline = clean(in.Discipline)
	in.Format = clean(in.Format)
	in.City = clean(in.City)
	in.Venue = clean(in.Venue)
	in.ShortDescription = clean(in.ShortDescription)
	in.Description = clean(in.Description)
	in.ImageURL = clean(in.ImageURL)
	in.OrganizerName = clean(in.OrganizerName)
	in.OrganizerURL = clean(in.OrganizerURL)
	in.Prize = clean(in.Prize)
	in.History = clean(in.History)
	if n := len([]rune(in.Name)); n < 2 || n > 200 {
		fields["name"] = "от 2 до 200 символов"
	}
	if !s.cfg.AllowedDiscipline(in.Discipline) {
		fields["discipline"] = "недопустимая дисциплина"
	}
	if in.City == "" || len([]rune(in.City)) > 100 {
		fields["city"] = "укажите город"
	}
	if n := len([]rune(in.ShortDescription)); n < 1 || n > 500 {
		fields["shortDescription"] = "от 1 до 500 символов"
	}
	if in.StartAt.IsZero() {
		fields["startAt"] = "укажите дату начала"
	}
	if in.EndAt.IsZero() {
		fields["endAt"] = "укажите дату окончания"
	}
	if !in.StartAt.IsZero() && !in.EndAt.IsZero() && !in.EndAt.After(in.StartAt.Time) {
		fields["endAt"] = "дата окончания должна быть позже начала"
	}
	if in.RegistrationEndsAt != nil && !in.RegistrationEndsAt.IsZero() && !in.StartAt.IsZero() && in.RegistrationEndsAt.After(in.StartAt.Time) {
		fields["registrationEndsAt"] = "регистрация должна закончиться до начала"
	}
	if in.TeamSize < 1 || in.TeamSize > 100 {
		fields["teamSize"] = "от 1 до 100"
	}
	if in.MaxTeams < 1 || in.MaxTeams > 10000 {
		fields["maxTeams"] = "минимум 1"
	}
	if len(in.Rules) > 50 {
		fields["rules"] = "не более 50 пунктов"
	}
	for _, r := range in.Rules {
		if len([]rune(r)) > 500 {
			fields["rules"] = "пункт правил длиннее 500 символов"
			break
		}
	}
	if len(in.Gallery) > 50 {
		fields["gallery"] = "не более 50 изображений"
	}
	positions := make(map[int]bool, len(in.Stages))
	for _, st := range in.Stages {
		if st.Position < 1 || st.Position > 3 {
			fields["stages"] = "этапов может быть не больше трёх"
			break
		}
		if positions[st.Position] {
			fields["stages"] = "Номера этапов не должны повторяться"
			break
		}
		positions[st.Position] = true
		if st.StartAt != nil && st.EndAt != nil && !st.EndAt.After(st.StartAt.Time) {
			fields["stages"] = "Дата окончания этапа должна быть позже начала"
			break
		}
		if len([]rune(st.Title)) > 200 {
			fields["stages"] = "название этапа длиннее 200 символов"
			break
		}
	}
	if len(in.ImageURL) > 512 || len(in.OrganizerURL) > 512 {
		fields["imageUrl"] = "слишком длинная ссылка"
	}
	return fields
}

func (s *Server) handleListTournaments(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	q := r.URL.Query()
	res, err := s.store.ListTournaments(r.Context(), clean(q.Get("discipline")), clean(q.Get("city")), clean(q.Get("status")), clean(q.Get("q")), page, limit, s.cfg.Location)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleGetTournament(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	t, err := s.store.GetTournament(r.Context(), id, s.cfg.Location)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleCreateTournament(w http.ResponseWriter, r *http.Request) {
	var in model.TournamentInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	if fields := s.validateTournament(&in); len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	t, err := s.store.CreateTournament(r.Context(), in, s.cfg.Location)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "tournament.create", "tournament", t.ID.String(), map[string]any{"name": t.Name, "publicNumber": t.PublicNumber})
	writeJSON(w, 201, t)
}

func (s *Server) handleUpdateTournament(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var patch map[string]json.RawMessage
	if err := decode(r, &patch); err != nil {
		writeError(w, err)
		return
	}
	var version *time.Time
	if raw, ok := patch["version"]; ok {
		if err := json.Unmarshal(raw, &version); err != nil {
			writeError(w, model.Validation(map[string]string{"version": "Некорректная версия турнира"}))
			return
		}
		delete(patch, "version")
	}
	if r.Method == http.MethodPatch && (version == nil || version.IsZero()) {
		writeError(w, model.Validation(map[string]string{"version": "Обновите карточку и повторите"}))
		return
	}
	for field := range patch {
		switch field {
		case "name", "discipline", "format", "city", "venue", "shortDescription", "description", "startAt", "endAt",
			"registrationEndsAt", "imageUrl", "rules", "teamSize", "maxTeams", "organizerName", "organizerUrl",
			"prize", "history", "winnerTeamId", "stages", "gallery":
		default:
			if r.Method == http.MethodPatch {
				writeError(w, model.Validation(map[string]string{field: "Поле нельзя изменить"}))
				return
			}
			delete(patch, field)
		}
	}
	t, err := s.store.PatchTournament(r.Context(), id, version, patch, s.cfg.Location, s.validateTournament)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "tournament.update", "tournament", id.String(), map[string]any{"name": t.Name})
	writeJSON(w, 200, t)
}

func (s *Server) handleDeleteTournament(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.DeleteTournament(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "tournament.delete", "tournament", id.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}

var _ = strings.TrimSpace
var _ = time.Now
