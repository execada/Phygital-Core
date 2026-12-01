package store

import (
	"context"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Store) ListNotifications(ctx context.Context, userID model.ID, unreadOnly bool, page, limit int) (*model.List[model.Notification], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE user_id=$1`
	if unreadOnly {
		where += ` AND read_at IS NULL`
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM notifications `+where, userID).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, user_id, type, title, message, (read_at IS NOT NULL), invitation_id, application_id, created_at
		FROM notifications `+where+` ORDER BY created_at DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Notification{}
	for rows.Next() {
		var n model.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Type, &n.Title, &n.Message, &n.Read, &n.InvitationID, &n.ApplicationID, &n.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return &model.List[model.Notification]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) UnreadCount(ctx context.Context, userID model.ID) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

func (s *Store) MarkNotificationRead(ctx context.Context, userID, id model.ID) error {
	ct, err := s.DB.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at, now()) WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkAllNotificationsRead(ctx context.Context, userID model.ID) (int64, error) {
	ct, err := s.DB.Exec(ctx, `UPDATE notifications SET read_at=now() WHERE user_id=$1 AND read_at IS NULL`, userID)
	if err != nil {
		return 0, err
	}
	return ct.RowsAffected(), nil
}

func (s *Store) Notify(ctx context.Context, userID model.ID, typ, title, message string, invitationID, applicationID *model.ID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id, application_id)
		VALUES ($1,$2,$3,$4,$5,$6)`, userID, typ, title, message, invitationID, applicationID)
	return err
}
