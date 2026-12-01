package api

import (
	"net/http"

	"github.com/phygitalcore/backend/internal/model"
)

// GET /users/search?q= — поиск зарегистрированных пользователей для приглашения в команду.
// Доступен администраторам и капитанам; не отдаёт email, телефон и другие приватные поля.
func (s *Server) handleSearchUsers(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u.Role != model.RoleAdmin {
		ok, err := s.store.IsAnyCaptain(r.Context(), u.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		if !ok {
			writeError(w, model.Err(403, "FORBIDDEN", "Поиск доступен капитанам команд"))
			return
		}
	}
	q := clean(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		writeJSON(w, 200, map[string]any{"items": []model.UserSearchItem{}})
		return
	}
	items, err := s.store.SearchUsersForInvite(r.Context(), q)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
