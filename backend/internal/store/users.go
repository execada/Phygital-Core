package store

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

const userColumns = `id, email, password_hash, role, status, first_name, last_name, phone, telegram,
	COALESCE(to_char(birth_date,'YYYY-MM-DD'),''), bio, avatar_url,
	(email_verified_at IS NOT NULL), must_change_password, token_version, created_at, updated_at`

func scanUser(row pgx.Row) (*model.UserPrivate, error) {
	var u model.UserPrivate
	var birth string
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.FirstName, &u.LastName,
		&u.Phone, &u.Telegram, &birth, &u.Bio, &u.AvatarURL, &u.EmailVerified, &u.MustChange,
		&u.TokenVersion, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if birth != "" {
		u.BirthDate = &birth
	}
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, email, hash, first, last string, role model.Role, verified bool) (*model.UserPrivate, error) {
	return s.CreateUserWithProfile(ctx, email, hash, model.ProfileInput{FirstName: first, LastName: last}, role, verified)
}

func (s *Store) CreateUserWithProfile(ctx context.Context, email, hash string, profile model.ProfileInput, role model.Role, verified bool) (*model.UserPrivate, error) {
	user, err := scanUser(s.DB.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,role,email_verified_at,phone,telegram,birth_date,bio,avatar_url)
        VALUES ($1,$2,$3,$4,$5,CASE WHEN $6 THEN now() ELSE NULL END,$7,$8,NULLIF($9::text,'')::date,$10,$11)
        RETURNING `+userColumns, email, hash, profile.FirstName, profile.LastName, role, verified, profile.Phone, profile.Telegram, profile.BirthDate, profile.Bio, profile.Avatar))
	if err != nil {
		if isUnique(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return user, nil
}

func (s *Store) GetUserByID(ctx context.Context, id model.ID) (*model.UserPrivate, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id=$1`, id))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*model.UserPrivate, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email=$1`, email))
}

func (s *Store) PatchProfile(ctx context.Context, id model.ID, in model.ProfilePatch) (*model.UserPrivate, error) {
	if in == (model.ProfilePatch{}) {
		return s.GetUserByID(ctx, id)
	}
	return scanUser(s.DB.QueryRow(ctx, `UPDATE users SET
		first_name=COALESCE($2::text, first_name), last_name=COALESCE($3::text, last_name),
		phone=COALESCE($4::text, phone), telegram=COALESCE($5::text, telegram),
		birth_date=CASE WHEN $6::text IS NULL THEN birth_date ELSE NULLIF($6::text, '')::date END,
		bio=COALESCE($7::text, bio), avatar_url=COALESCE($8::text, avatar_url), updated_at=now()
		WHERE id=$1 RETURNING `+userColumns,
		id, in.FirstName, in.LastName, in.Phone, in.Telegram, in.BirthDate, in.Bio, in.Avatar))
}

func (s *Store) UpdatePassword(ctx context.Context, id model.ID, hash string, mustChange bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET password_hash=$2, must_change_password=$3, token_version=token_version+1, updated_at=now() WHERE id=$1`, id, hash, mustChange)
	return err
}

func (s *Store) BumpTokenVersion(ctx context.Context, id model.ID) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET token_version=token_version+1, updated_at=now() WHERE id=$1`, id)
	return err
}

// Serialize all operations that can remove an active administrator. The lock is
// transaction-scoped and separate from team locks used by account deletion.
func guardActiveAdmin(ctx context.Context, tx pgx.Tx, id model.ID, remainsActiveAdmin bool) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1346918727, 1)`); err != nil {
		return err
	}
	var activeAdmin bool
	if err := tx.QueryRow(ctx, `SELECT role='ADMIN' AND status='ACTIVE' FROM users WHERE id=$1`, id).Scan(&activeAdmin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !activeAdmin || remainsActiveAdmin {
		return nil
	}
	var another bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role='ADMIN' AND status='ACTIVE' AND id<>$1)`, id).Scan(&another); err != nil {
		return err
	}
	if !another {
		return model.Err(409, "LAST_ADMIN", "Нельзя отключить последнего активного администратора")
	}
	return nil
}

func (s *Store) AdminUpdateUser(ctx context.Context, id model.ID, first, last, email, phone, telegram, birth, bio, avatar string, role model.Role, status model.UserStatus) (*model.UserPrivate, error) {
	var updated *model.UserPrivate
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := guardActiveAdmin(ctx, tx, id, role == model.RoleAdmin && status == model.UserActive); err != nil {
			return err
		}
		var err error
		updated, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET first_name=$2, last_name=$3, email=$4, phone=$5, telegram=$6,
			birth_date=NULLIF($7::text, '')::date, bio=$8, avatar_url=$9, role=$10, status=$11,
			email_verified_at=CASE WHEN email<>$4 THEN NULL ELSE email_verified_at END,
			token_version=token_version+CASE WHEN email<>$4 OR role<>$10 OR status<>$11 THEN 1 ELSE 0 END,
			updated_at=now() WHERE id=$1 RETURNING `+userColumns,
			id, first, last, email, phone, telegram, birth, bio, avatar, role, status))
		return err
	})
	if isUnique(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteUser removes the account. Teams captained by the user are deleted first,
// then the user row cascades memberships, invitations and notifications.
func (s *Store) DeleteUser(ctx context.Context, id model.ID) error {
	return s.deleteUser(ctx, id, true)
}

// DeleteNonCaptain preserves the administrative UI's transfer-before-delete rule.
// The account lock serializes the check with concurrent captain FK changes.
func (s *Store) DeleteNonCaptain(ctx context.Context, id model.ID) error {
	return s.deleteUser(ctx, id, false)
}

func (s *Store) deleteUser(ctx context.Context, id model.ID, cascadeTeams bool) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := guardActiveAdmin(ctx, tx, id, false); err != nil {
			return err
		}
		if !cascadeTeams {
			var locked model.ID
			if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			var captain bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM teams WHERE captain_user_id=$1)`, id).Scan(&captain); err != nil {
				return err
			}
			if captain {
				return model.Err(409, "CAPTAIN_TRANSFER_REQUIRED", "Сначала назначьте другого капитана в командах пользователя")
			}
		} else if _, err := tx.Exec(ctx, `DELETE FROM teams WHERE captain_user_id=$1`, id); err != nil {
			return err
		}
		ct, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Store) ListUsers(ctx context.Context, search, role string, page, limit int) (*model.List[model.User], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(first_name || ' ' || last_name) LIKE $` + itoa(len(args)) + ` OR lower(last_name || ' ' || first_name) LIKE $` + itoa(len(args)) + ` OR lower(email) LIKE $` + itoa(len(args)) + ` OR phone LIKE $` + itoa(len(args)) + `)`
	}
	if role != "" {
		args = append(args, role)
		where += ` AND role=$` + itoa(len(args))
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT `+userColumns+` FROM users `+where+` ORDER BY created_at DESC, id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.User, 0, limit)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, u.User)
	}
	return &model.List[model.User]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users WHERE role='ADMIN'`).Scan(&n)
	return n, err
}

func (s *Store) Track(ctx context.Context, userID model.ID, event string) {
	_, _ = s.DB.Exec(ctx, `INSERT INTO analytics_events(user_id, type) VALUES ($1,$2)`, nullableID(userID), event)
}

func nullableID(id model.ID) any {
	if id == 0 {
		return nil
	}
	return int64(id)
}

func itoa(n int) string { return strconv.Itoa(n) }

func (s *Store) IsAnyCaptain(ctx context.Context, userID model.ID) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM teams WHERE captain_user_id=$1)`, userID).Scan(&ok)
	return ok, err
}

// SearchUsersForInvite returns active users by name, email or phone without exposing private fields.
func (s *Store) SearchUsersForInvite(ctx context.Context, q string, excludeID model.ID, page int) ([]model.UserSearchItem, bool, error) {
	needle := strings.Join(strings.Fields(q), " ")
	phone := ""
	if strings.IndexFunc(needle, func(r rune) bool {
		return !(r >= '0' && r <= '9' || strings.ContainsRune("+() -", r))
	}) == -1 {
		phone = strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, needle)
	}
	const size = 20
	offset := (int64(page) - 1) * size
	// Filter and page users before resolving their memberships. Keep literal
	// substring semantics even when the query includes SQL pattern characters.
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(needle) + "%"
	rows, err := s.DB.Query(ctx, `SELECT u.id,u.first_name,u.last_name,u.avatar_url,
     ARRAY(SELECT DISTINCT tm.discipline FROM team_members tm WHERE tm.user_id=u.id ORDER BY tm.discipline)
     FROM users u
     WHERE u.role='USER' AND u.status='ACTIVE' AND u.id<>$3
       AND ($1::text='' OR lower(u.first_name || ' ' || u.last_name) LIKE lower($6)
         OR lower(u.last_name || ' ' || u.first_name) LIKE lower($6)
         OR u.email=$1::text::citext
         OR (length($2::text)>=4 AND u.phone<>'' AND regexp_replace(u.phone, '[^0-9]', '', 'g') LIKE '%' || $2 || '%'))
     ORDER BY u.email=$1::text::citext DESC, u.first_name,u.last_name,u.id
     LIMIT $4 OFFSET $5`, needle, phone, excludeID, size+1, offset, pattern)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := []model.UserSearchItem{}
	for rows.Next() {
		var it model.UserSearchItem
		if err := rows.Scan(&it.ID, &it.FirstName, &it.LastName, &it.AvatarURL, &it.Disciplines); err != nil {
			return nil, false, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(items) > size {
		return items[:size], true, nil
	}
	return items, false, nil
}
