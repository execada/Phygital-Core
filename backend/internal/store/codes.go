package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

type Code struct {
	ID        model.ID
	UserID    *model.ID
	Hash      string
	ExpiresAt time.Time
	Attempts  int
}

func (s *Store) IssueCode(ctx context.Context, email string, userID model.ID, purpose, hash string, ttl time.Duration) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET consumed_at=now() WHERE email=$1 AND purpose=$2 AND consumed_at IS NULL`, email, purpose); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_codes(email, user_id, purpose, code_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`,
			email, nullableID(userID), purpose, hash, time.Now().Add(ttl))
		return err
	})
}

func (s *Store) ActiveCode(ctx context.Context, email, purpose string) (*Code, error) {
	var c Code
	err := s.DB.QueryRow(ctx, `SELECT id, user_id, code_hash, expires_at, attempts FROM email_codes
		WHERE email=$1 AND purpose=$2 AND consumed_at IS NULL ORDER BY created_at DESC LIMIT 1`, email, purpose).
		Scan(&c.ID, &c.UserID, &c.Hash, &c.ExpiresAt, &c.Attempts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func (s *Store) BumpCodeAttempts(ctx context.Context, id model.ID) error {
	_, err := s.DB.Exec(ctx, `UPDATE email_codes SET attempts=attempts+1 WHERE id=$1`, id)
	return err
}

func (s *Store) ConsumeCode(ctx context.Context, id model.ID) error {
	_, err := s.DB.Exec(ctx, `UPDATE email_codes SET consumed_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) CodeCooldown(ctx context.Context, email, purpose string, cooldown time.Duration) (bool, error) {
	var last time.Time
	err := s.DB.QueryRow(ctx, `SELECT created_at FROM email_codes WHERE email=$1 AND purpose=$2 ORDER BY created_at DESC LIMIT 1`, email, purpose).Scan(&last)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return time.Since(last) < cooldown, nil
}
