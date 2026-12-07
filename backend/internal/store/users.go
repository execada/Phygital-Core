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
	var id model.ID
	err := s.DB.QueryRow(ctx, `INSERT INTO users(email, password_hash, first_name, last_name, role, email_verified_at)
		VALUES ($1,$2,$3,$4,$5,CASE WHEN $6 THEN now() ELSE NULL END) RETURNING id`,
		email, hash, first, last, role, verified).Scan(&id)
	if err != nil {
		if isUnique(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

func (s *Store) GetUserByID(ctx context.Context, id model.ID) (*model.UserPrivate, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id=$1`, id))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*model.UserPrivate, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email=$1`, email))
}

func (s *Store) UpdateProfile(ctx context.Context, id model.ID, first, last, phone, telegram, birth, bio, avatar string) (*model.UserPrivate, error) {
	var bd any
	if birth != "" {
		bd = birth
	}
	_, err := s.DB.Exec(ctx, `UPDATE users SET first_name=$2, last_name=$3, phone=$4, telegram=$5,
		birth_date=$6::date, bio=$7, avatar_url=$8, updated_at=now() WHERE id=$1`,
		id, first, last, phone, telegram, bd, bio, avatar)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

func (s *Store) UpdatePassword(ctx context.Context, id model.ID, hash string, mustChange bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET password_hash=$2, must_change_password=$3, token_version=token_version+1, updated_at=now() WHERE id=$1`, id, hash, mustChange)
	return err
}

func (s *Store) BumpTokenVersion(ctx context.Context, id model.ID) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET token_version=token_version+1, updated_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) AdminUpdateUser(ctx context.Context, id model.ID, first, last, email, phone, telegram, birth, bio, avatar string, role model.Role, status model.UserStatus) (*model.UserPrivate, error) {
	var bd any
	if birth != "" {
		bd = birth
	}
	_, err := s.DB.Exec(ctx, `UPDATE users SET first_name=$2, last_name=$3, email=$4, phone=$5, telegram=$6,
		birth_date=$7::date, bio=$8, avatar_url=$9, role=$10, status=$11, updated_at=now() WHERE id=$1`,
		id, first, last, email, phone, telegram, bd, bio, avatar, role, status)
	if err != nil {
		if isUnique(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

// DeleteUser removes the account. Teams captained by the user are deleted first,
// then the user row cascades memberships, invitations and notifications.
func (s *Store) DeleteUser(ctx context.Context, id model.ID) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM teams WHERE captain_user_id=$1`, id); err != nil {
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
		where += ` AND (lower(first_name) LIKE $` + itoa(len(args)) + ` OR lower(last_name) LIKE $` + itoa(len(args)) + ` OR lower(email) LIKE $` + itoa(len(args)) + ` OR phone LIKE $` + itoa(len(args)) + `)`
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
	rows, err := s.DB.Query(ctx, `SELECT `+userColumns+` FROM users `+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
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
	rows, err := s.DB.Query(ctx, `SELECT u.id, u.first_name, u.last_name, u.avatar_url,
		COALESCE(array_agg(DISTINCT tm.discipline ORDER BY tm.discipline) FILTER (WHERE tm.discipline IS NOT NULL), '{}') AS disciplines
		FROM users u
		LEFT JOIN team_members tm ON tm.user_id=u.id
		WHERE u.role='USER' AND u.status='ACTIVE' AND u.id <> $3
		  AND ($1::text = '' OR strpos(lower(u.first_name || ' ' || u.last_name), lower($1)) > 0
		       OR strpos(lower(u.last_name || ' ' || u.first_name), lower($1)) > 0
		       OR u.email=$1::text::citext
		       OR (length($2::text) >= 4 AND strpos(regexp_replace(u.phone, '[^0-9]', '', 'g'), $2) > 0))
		GROUP BY u.id
		ORDER BY u.email=$1::text::citext DESC, u.first_name, u.last_name, u.id
		LIMIT $4 OFFSET $5`, needle, phone, excludeID, size+1, offset)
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
