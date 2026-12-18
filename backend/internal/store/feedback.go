package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

const feedbackColumns = `id, name, email, topic, message, status, created_at, updated_at, viewed_at`

func scanFeedback(row pgx.Row) (*model.Feedback, error) {
	var f model.Feedback
	err := row.Scan(&f.ID, &f.Name, &f.Email, &f.Topic, &f.Message, &f.Status, &f.CreatedAt, &f.UpdatedAt, &f.ViewedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &f, nil
}

func (s *Store) CreateFeedback(ctx context.Context, in model.FeedbackInput) (*model.Feedback, error) {
	var id model.ID
	err := s.DB.QueryRow(ctx, `INSERT INTO feedback(name,email,topic,message) VALUES ($1,$2,$3,$4) RETURNING id`,
		in.Name, in.Email, in.Topic, in.Message).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetFeedback(ctx, id)
}

func (s *Store) GetFeedback(ctx context.Context, id model.ID) (*model.Feedback, error) {
	return scanFeedback(s.DB.QueryRow(ctx, `SELECT `+feedbackColumns+` FROM feedback WHERE id=$1`, id))
}

func (s *Store) ListFeedback(ctx context.Context, search string, page, limit int, statusFilter string) (*model.List[model.Feedback], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if statusFilter == "unread" {
		where += ` AND status='new' AND viewed_at IS NULL`
	} else if statusFilter != "" {
		args = append(args, statusFilter)
		where += ` AND status=$` + itoa(len(args))
	}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(name) LIKE $` + itoa(len(args)) + ` OR lower(email) LIKE $` + itoa(len(args)) + ` OR lower(message) LIKE $` + itoa(len(args)) + `)`
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM feedback `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT `+feedbackColumns+` FROM feedback `+where+`
		ORDER BY created_at DESC, id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *f)
	}
	return &model.List[model.Feedback]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) MarkFeedbackViewed(ctx context.Context, id model.ID) (*model.Feedback, error) {
	ct, err := s.DB.Exec(ctx, `UPDATE feedback SET viewed_at=COALESCE(viewed_at, now()), updated_at=now() WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	if ct.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetFeedback(ctx, id)
}

func (s *Store) SetFeedbackStatus(ctx context.Context, id model.ID, status model.FeedbackStatus) (*model.Feedback, error) {
	ct, err := s.DB.Exec(ctx, `UPDATE feedback SET status=$2, updated_at=now(), viewed_at=COALESCE(viewed_at, now()) WHERE id=$1`, id, status)
	if err != nil {
		return nil, err
	}
	if ct.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetFeedback(ctx, id)
}
