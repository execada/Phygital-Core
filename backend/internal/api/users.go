package api

import (
	"net/http"

	"github.com/phygitalcore/backend/internal/model"
)

// GET /users/search — каталог и поиск игроков для приглашения в команду.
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
	page, _ := pageParams(r)
	if page > 2147483647 {
		writeError(w, model.Err(400, "INVALID_PAGE", "Некорректный номер страницы"))
		return
	}
	if len(q) > 1024 || (q != "" && len([]rune(q)) < 2) {
		writeJSON(w, 200, map[string]any{"items": []model.UserSearchItem{}, "hasMore": false})
		return
	}
	items, hasMore, err := s.store.SearchUsersForInvite(r.Context(), q, u.ID, page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "hasMore": hasMore})
}
