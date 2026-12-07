package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Store) IssueCode(ctx context.Context, email string, userID model.ID, purpose, hash string, ttl time.Duration) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		// Use the same user-before-code lock order as confirmation and reset.
		u, err := lockedUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		if u.Status != model.UserActive || !strings.EqualFold(u.Email, email) || (purpose == "verify_email" && u.EmailVerified) {
			return model.Err(409, "CODE_UNAVAILABLE", "Невозможно отправить код для этого адреса")
		}
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET consumed_at=now() WHERE email=$1 AND purpose=$2 AND consumed_at IS NULL`, email, purpose); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO email_codes(email, user_id, purpose, code_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`,
			email, nullableID(userID), purpose, hash, time.Now().Add(ttl))
		return err
	})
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
