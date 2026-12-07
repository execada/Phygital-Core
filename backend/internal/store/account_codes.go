package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
)

func lockedUser(ctx context.Context, tx pgx.Tx, id model.ID) (*model.UserPrivate, error) {
	return scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id=$1 FOR UPDATE`, id))
}

func emailChangeSession(u, session *model.UserPrivate, newEmail string) error {
	if u.Status != model.UserActive || u.TokenVersion != session.TokenVersion || !strings.EqualFold(u.Email, session.Email) {
		return model.Err(401, "SESSION_REVOKED", "Сессия завершена, войдите снова")
	}
	if strings.EqualFold(u.Email, newEmail) {
		return model.Err(400, "SAME_EMAIL", "Новый email совпадает с текущим")
	}
	return nil
}

func (s *Store) RequestEmailChange(ctx context.Context, session *model.UserPrivate, newEmail, hash string, ttl time.Duration) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		u, err := lockedUser(ctx, tx, session.ID)
		if err != nil {
			return err
		}
		if err := emailChangeSession(u, session, newEmail); err != nil {
			return err
		}
		var taken, cooldown bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1::citext),
			EXISTS(SELECT 1 FROM email_codes WHERE purpose='change_email' AND user_id=$2
			AND created_at > now() - interval '1 minute')`, newEmail, u.ID).Scan(&taken, &cooldown); err != nil {
			return err
		}
		if taken {
			return model.Err(409, "EMAIL_TAKEN", "Пользователь с таким email уже существует")
		}
		if cooldown {
			return model.Err(429, "COOLDOWN", "Код уже отправлен, подождите минуту")
		}
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET consumed_at=now()
			WHERE user_id=$1 AND purpose='change_email' AND consumed_at IS NULL`, u.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO email_codes(email, user_id, purpose, code_hash, expires_at, token_version)
			VALUES ($1,$2,'change_email',$3,$4,$5)`, newEmail, u.ID, hash, time.Now().Add(ttl), u.TokenVersion)
		return err
	})
}

// checkAccountCode returns a rejected code separately from a DB error so that a
// failed attempt is committed even when the request returns an application error.
func checkAccountCode(ctx context.Context, tx pgx.Tx, u *model.UserPrivate, email, purpose, code string) (rejected, err error) {
	var id model.ID
	var hash string
	var expiresAt time.Time
	var attempts int
	err = tx.QueryRow(ctx, `SELECT id, code_hash, expires_at, attempts FROM email_codes
		WHERE user_id=$1 AND email=$2 AND purpose=$3 AND consumed_at IS NULL
		AND (purpose != 'change_email' OR token_version=$4)
		ORDER BY created_at DESC, id DESC LIMIT 1 FOR UPDATE`, u.ID, email, purpose, u.TokenVersion).
		Scan(&id, &hash, &expiresAt, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalidAccountCode(), nil
	}
	if err != nil {
		return nil, err
	}
	if !time.Now().Before(expiresAt) {
		return model.Err(400, "CODE_EXPIRED", "Код истёк, запросите новый"), nil
	}
	if attempts >= 5 {
		return model.Err(429, "TOO_MANY_ATTEMPTS", "Слишком много попыток, запросите новый код"), nil
	}
	if !security.CheckCode(hash, code) {
		_, err = tx.Exec(ctx, `UPDATE email_codes SET attempts=attempts+1 WHERE id=$1`, id)
		return invalidAccountCode(), err
	}
	_, err = tx.Exec(ctx, `UPDATE email_codes SET consumed_at=now() WHERE id=$1`, id)
	return nil, err
}

func invalidAccountCode() error {
	return model.Err(400, "INVALID_CODE", "Неверный или истёкший код")
}

func (s *Store) ConfirmEmailChange(ctx context.Context, session *model.UserPrivate, newEmail, code string) (*model.UserPrivate, error) {
	var updated *model.UserPrivate
	var rejected error
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		u, err := lockedUser(ctx, tx, session.ID)
		if err != nil {
			return err
		}
		if err := emailChangeSession(u, session, newEmail); err != nil {
			return err
		}
		rejected, err = checkAccountCode(ctx, tx, u, newEmail, "change_email", code)
		if rejected != nil || err != nil {
			return err
		}
		updated, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET email=$2, email_verified_at=now(),
			token_version=token_version+1, updated_at=now() WHERE id=$1 RETURNING `+userColumns, u.ID, newEmail))
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE email_codes SET consumed_at=now() WHERE user_id=$1 AND consumed_at IS NULL`, u.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, rejected
}

func (s *Store) VerifyEmailWithCode(ctx context.Context, email, code string) (*model.UserPrivate, error) {
	var updated *model.UserPrivate
	var rejected error
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		u, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email=$1 FOR UPDATE`, email))
		if errors.Is(err, ErrNotFound) {
			return invalidAccountCode()
		}
		if err != nil {
			return err
		}
		if u.Status != model.UserActive || u.EmailVerified {
			return invalidAccountCode()
		}
		rejected, err = checkAccountCode(ctx, tx, u, email, "verify_email", code)
		if rejected != nil || err != nil {
			return err
		}
		updated, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET email_verified_at=now(), updated_at=now()
			WHERE id=$1 RETURNING `+userColumns, u.ID))
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, rejected
}

func (s *Store) ResetPasswordWithCode(ctx context.Context, userID model.ID, email, code, passwordHash string) error {
	var rejected error
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		u, err := lockedUser(ctx, tx, userID)
		if errors.Is(err, ErrNotFound) {
			return invalidAccountCode()
		}
		if err != nil {
			return err
		}
		if u.Status != model.UserActive || !strings.EqualFold(u.Email, email) {
			return invalidAccountCode()
		}
		rejected, err = checkAccountCode(ctx, tx, u, email, "reset_password", code)
		if rejected != nil || err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE users SET password_hash=$2, must_change_password=false,
			token_version=token_version+1, updated_at=now() WHERE id=$1`, u.ID, passwordHash)
		return err
	})
	if err != nil {
		return err
	}
	return rejected
}
