package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Store) InsertLog(ctx context.Context, admin *model.UserPrivate, action, entityType, entityID string, details map[string]any, ip string) error {
	if details == nil {
		details = map[string]any{}
	}
	raw, _ := json.Marshal(details)
	_, err := s.DB.Exec(ctx, `INSERT INTO admin_logs(admin_id, admin_name, action, entity_type, entity_id, details, ip)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, adminID(admin), adminName(admin), action, entityType, entityID, raw, ip)
	return err
}

func adminID(u *model.UserPrivate) any {
	if u == nil {
		return nil
	}
	return int64(u.ID)
}

func adminName(u *model.UserPrivate) string {
	if u == nil {
		return "system"
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

func (s *Store) ListLogs(ctx context.Context, search, action, entityType string, page, limit int) (*model.List[model.AdminLog], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(admin_name) LIKE $` + itoa(len(args)) + ` OR lower(action) LIKE $` + itoa(len(args)) + ` OR lower(entity_type) LIKE $` + itoa(len(args)) + ` OR entity_id LIKE $` + itoa(len(args)) + `)`
	}
	if action != "" {
		args = append(args, action)
		where += ` AND action=$` + itoa(len(args))
	}
	if entityType != "" {
		args = append(args, entityType)
		where += ` AND entity_type=$` + itoa(len(args))
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM admin_logs `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT id, admin_id, admin_name, action, entity_type, entity_id, details, ip, created_at
		FROM admin_logs `+where+` ORDER BY created_at DESC, id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.AdminLog{}
	for rows.Next() {
		var l model.AdminLog
		var details []byte
		if err := rows.Scan(&l.ID, &l.AdminID, &l.AdminName, &l.Action, &l.EntityType, &l.EntityID, &details, &l.IP, &l.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(details, &l.Details)
		items = append(items, l)
	}
	return &model.List[model.AdminLog]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}
