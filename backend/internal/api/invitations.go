package api

import (
	"net/http"
	"strings"

	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/store"
)

func (s *Server) handleCreateInvitation(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in struct {
		TeamID      model.ID `json:"teamId"`
		RecipientID model.ID `json:"recipientId"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	if in.TeamID <= 0 || in.RecipientID <= 0 {
		writeError(w, model.Validation(map[string]string{"recipientId": "укажите команду и пользователя"}))
		return
	}
	if in.RecipientID == u.ID {
		writeError(w, model.Err(400, "SELF_INVITE", "Нельзя пригласить самого себя"))
		return
	}
	inv, err := s.store.CreateInvitation(r.Context(), in.TeamID, u.ID, in.RecipientID)
	if err != nil {
		writeError(w, err)
		return
	}
	s.store.Track(r.Context(), u.ID, "invitation_send")
	writeJSON(w, 201, inv)
}

func (s *Server) handleCreateJoinRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	u := s.currentUser(r)
	request, err := s.store.CreateJoinRequest(r.Context(), id, u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, request)
}

func (s *Server) handleListInvitations(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	page, limit := pageParams(r)
	box := r.URL.Query().Get("box")
	if box == "" {
		box = "incoming"
	}
	res, err := s.store.ListInvitations(r.Context(), u.ID, box, r.URL.Query().Get("status"), page, limit, false)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAdminListInvitations(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	res, err := s.store.ListInvitations(r.Context(), 0, "all", r.URL.Query().Get("status"), page, limit, true)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	s.respondInvitation(w, r, true)
}

func (s *Server) handleDeclineInvitation(w http.ResponseWriter, r *http.Request) {
	s.respondInvitation(w, r, false)
}

func (s *Server) respondInvitation(w http.ResponseWriter, r *http.Request, accept bool) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	u := s.currentUser(r)
	if err := s.store.RespondInvitation(r.Context(), id, u.ID, accept); err != nil {
		writeError(w, err)
		return
	}
	inv, err := s.store.GetInvitation(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, inv)
}

func (s *Server) handleInvitationStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	switch strings.ToLower(clean(in.Status)) {
	case "accepted":
		s.respondInvitation(w, r, true)
	case "declined":
		s.respondInvitation(w, r, false)
	default:
		writeError(w, model.Validation(map[string]string{"status": "допустимо accepted или declined"}))
	}
}

func (s *Server) handleCancelInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	u := s.currentUser(r)
	if err := s.store.CancelInvitation(r.Context(), id, u.ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	page, limit := pageParams(r)
	w.Header().Set("Cache-Control", "no-store")
	var view store.NotificationView
	switch r.URL.Query().Get("unreadOnly") {
	case "":
		view = store.NotificationsActive
	case "true":
		view = store.NotificationsUnread
	case "false":
		view = store.NotificationsHistory
	default:
		writeError(w, model.Validation(map[string]string{"unreadOnly": "допустимо true или false"}))
		return
	}
	res, err := s.store.ListNotifications(r.Context(), u.ID, view, page, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleUnreadCount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	n, err := s.store.UnreadCount(r.Context(), s.currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"count": n})
}

func (s *Server) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.MarkNotificationRead(r.Context(), s.currentUser(r).ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleMarkAllRead(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.MarkAllNotificationsRead(r.Context(), s.currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]int64{"updated": n})
}
