package api

import (
	"net/http"
	"time"

	"github.com/phygitalcore/backend/internal/model"
)

var feedbackTopics = []string{
	"Участие в турнире",
	"Регистрация команды",
	"Правила турнира",
	"Предложение сотрудничества",
	"Технические вопросы",
	"Другое",
}

func validTopic(v string) bool {
	for _, t := range feedbackTopics {
		if t == v {
			return true
		}
	}
	return false
}

func (s *Server) handleCreateFeedback(w http.ResponseWriter, r *http.Request) {
	if !s.allow(w, r, "feedback", 5, time.Minute) {
		return
	}
	var in model.FeedbackInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Name = clean(in.Name)
	in.Email = clean(in.Email)
	in.Topic = clean(in.Topic)
	in.Message = clean(in.Message)
	fields := map[string]string{}
	if n := len([]rune(in.Name)); n < 2 || n > 100 {
		fields["name"] = "от 2 до 100 символов"
	}
	if !validEmail(in.Email) {
		fields["email"] = "некорректный email"
	}
	if !validTopic(in.Topic) {
		fields["topic"] = "выберите тему из списка"
	}
	if n := len([]rune(in.Message)); n < 1 || n > 2000 {
		fields["message"] = "от 1 до 2000 символов"
	}
	if len(fields) > 0 {
		writeError(w, model.Validation(fields))
		return
	}
	f, err := s.store.CreateFeedback(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, f)
}

func (s *Server) handleAdminListFeedback(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	q := r.URL.Query()
	res, err := s.store.ListFeedback(r.Context(), clean(q.Get("q")), page, limit, clean(q.Get("status")))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAdminGetFeedback(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	f, err := s.store.GetFeedback(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, f)
}

func (s *Server) handleFeedbackViewed(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	f, err := s.store.MarkFeedbackViewed(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, f)
}

func (s *Server) handleFeedbackStatus(w http.ResponseWriter, r *http.Request) {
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
	status := model.FeedbackStatus(clean(in.Status))
	if status != model.FeedbackNew && status != model.FeedbackInProgress && status != model.FeedbackClosed {
		writeError(w, model.Validation(map[string]string{"status": "допустимо new, in_progress или closed"}))
		return
	}
	f, err := s.store.SetFeedbackStatus(r.Context(), id, status)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "feedback.status", "feedback", id.String(), map[string]any{"status": string(status)})
	writeJSON(w, 200, f)
}
