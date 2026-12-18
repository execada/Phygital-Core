package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Store) CreateTeam(ctx context.Context, name, discipline string, captain model.ID) (*model.Team, error) {
	var id model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO teams(name, discipline, captain_user_id) VALUES ($1,$2,$3) RETURNING id`, name, discipline, captain).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, id, captain, discipline); err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTeam(ctx, id)
}

func (s *Store) GetTeam(ctx context.Context, id model.ID) (*model.Team, error) {
	var t model.Team
	err := s.DB.QueryRow(ctx, `SELECT t.id, t.name, t.discipline, t.captain_user_id, t.created_at, t.updated_at
		FROM teams t WHERE t.id=$1`, id).Scan(&t.ID, &t.Name, &t.Discipline, &t.CaptainID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	members, err := s.teamMembers(ctx, []model.ID{id})
	if err != nil {
		return nil, err
	}
	t.Members = members[id]
	if t.Members == nil {
		t.Members = []model.TeamMember{}
	}
	t.MemberCount = len(t.Members)
	for _, m := range t.Members {
		if m.Captain {
			t.CaptainName = strings.TrimSpace(m.FirstName + " " + m.LastName)
			break
		}
	}
	return &t, nil
}

func (s *Store) teamMembers(ctx context.Context, ids []model.ID) (map[model.ID][]model.TeamMember, error) {
	out := map[model.ID][]model.TeamMember{}
	if len(ids) == 0 {
		return out, nil
	}
	// Resolve only the users in this page of rosters. A plain join can scan
	// the entire user directory for each page when the planner prefers a hash join.
	rows, err := s.DB.Query(ctx, `SELECT tm.team_id, u.id, u.first_name, u.last_name, u.avatar_url,
		(tm.user_id = t.captain_user_id), tm.joined_at
		FROM team_members tm
		JOIN LATERAL (
          SELECT id, first_name, last_name, avatar_url
          FROM users WHERE id=tm.user_id LIMIT 1
        ) u ON true
		JOIN teams t ON t.id=tm.team_id
		WHERE tm.team_id = ANY($1)
		ORDER BY (tm.user_id = t.captain_user_id) DESC, tm.joined_at, tm.user_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var teamID model.ID
		var m model.TeamMember
		if err := rows.Scan(&teamID, &m.UserID, &m.FirstName, &m.LastName, &m.AvatarURL, &m.Captain, &m.JoinedAt); err != nil {
			return nil, err
		}
		out[teamID] = append(out[teamID], m)
	}
	return out, rows.Err()
}

func (s *Store) ListTeams(ctx context.Context, discipline, search string, page, limit int) (*model.List[model.Team], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if discipline != "" {
		args = append(args, discipline)
		where += ` AND t.discipline=$` + itoa(len(args))
	}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(t.name) LIKE $` + itoa(len(args)) + ` OR lower(t.discipline) LIKE $` + itoa(len(args)) + `)`
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM teams t `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT t.id, t.name, t.discipline, t.captain_user_id, t.created_at, t.updated_at
		FROM teams t `+where+` ORDER BY t.created_at DESC, t.id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	teams, err := s.collectTeams(ctx, rows)
	if err != nil {
		return nil, err
	}
	return &model.List[model.Team]{Items: teams, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, nil
}

func (s *Store) collectTeams(ctx context.Context, rows pgx.Rows) ([]model.Team, error) {
	teams := []model.Team{}
	ids := []model.ID{}
	for rows.Next() {
		var t model.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.Discipline, &t.CaptainID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		teams = append(teams, t)
		ids = append(ids, t.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	members, err := s.teamMembers(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range teams {
		teams[i].Members = members[teams[i].ID]
		if teams[i].Members == nil {
			teams[i].Members = []model.TeamMember{}
		}
		teams[i].MemberCount = len(teams[i].Members)
		for _, m := range teams[i].Members {
			if m.Captain {
				teams[i].CaptainName = strings.TrimSpace(m.FirstName + " " + m.LastName)
			}
		}
	}
	return teams, nil
}

func (s *Store) UpdateTeamName(ctx context.Context, id model.ID, name string) (*model.Team, error) {
	ct, err := s.DB.Exec(ctx, `UPDATE teams SET name=$2, updated_at=now() WHERE id=$1`, id, name)
	if err != nil {
		return nil, err
	}
	if ct.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetTeam(ctx, id)
}

func (s *Store) DeleteTeam(ctx context.Context, id model.ID) error {
	ct, err := s.DB.Exec(ctx, `DELETE FROM teams WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) IsCaptain(ctx context.Context, teamID, userID model.ID) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM teams WHERE id=$1 AND captain_user_id=$2)`, teamID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) IsMember(ctx context.Context, teamID, userID model.ID) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id=$1 AND user_id=$2)`, teamID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) MemberCount(ctx context.Context, teamID model.ID) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM team_members WHERE team_id=$1`, teamID).Scan(&n)
	return n, err
}

func (s *Store) AddMember(ctx context.Context, teamID, userID model.ID) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var discipline string
		if err := tx.QueryRow(ctx, `SELECT discipline FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&discipline); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, teamID, userID, discipline); err != nil {
			if isUnique(err) || isFK(err) {
				return ErrConflict
			}
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE teams SET updated_at=now() WHERE id=$1`, teamID)
		return err
	})
}

func (s *Store) RemoveMember(ctx context.Context, teamID, userID model.ID) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var captain model.ID
		if err := tx.QueryRow(ctx, `SELECT captain_user_id FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&captain); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if captain == userID {
			return ErrConflict
		}
		ct, err := tx.Exec(ctx, `DELETE FROM team_members WHERE team_id=$1 AND user_id=$2`, teamID, userID)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `UPDATE teams SET updated_at=now() WHERE id=$1`, teamID)
		return err
	})
}

func (s *Store) AssignCaptain(ctx context.Context, teamID, userID model.ID) (*model.Team, error) {
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var oldCaptain model.ID
		if err := tx.QueryRow(ctx, `SELECT captain_user_id FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&oldCaptain); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id=$1 AND user_id=$2)`, teamID, userID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		ct, err := tx.Exec(ctx, `UPDATE teams SET captain_user_id=$2, updated_at=now() WHERE id=$1`, teamID, userID)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		if oldCaptain != userID {
			_, err := tx.Exec(ctx, `WITH moved AS (
				UPDATE team_invitations SET recipient_id=$2
				WHERE team_id=$1 AND kind='join_request' AND status='pending' RETURNING id
			) UPDATE notifications SET user_id=$2, read_at=NULL
			WHERE invitation_id IN (SELECT id FROM moved) AND user_id=$3 AND type='team_invitation'`, teamID, userID, oldCaptain)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTeam(ctx, teamID)
}

// LeaveTeam removes the user. If the user is the captain, the team is deleted.
func (s *Store) LeaveTeam(ctx context.Context, teamID, userID model.ID) (deleted bool, err error) {
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var captain model.ID
		if err := tx.QueryRow(ctx, `SELECT captain_user_id FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&captain); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if captain == userID {
			deleted = true
			_, err := tx.Exec(ctx, `DELETE FROM teams WHERE id=$1`, teamID)
			return err
		}
		ct, err := tx.Exec(ctx, `DELETE FROM team_members WHERE team_id=$1 AND user_id=$2`, teamID, userID)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	return deleted, err
}

func (s *Store) TeamsOfUser(ctx context.Context, userID model.ID) ([]model.Team, error) {
	rows, err := s.DB.Query(ctx, `SELECT t.id,t.name,t.discipline,t.captain_user_id,t.created_at,t.updated_at FROM teams t JOIN team_members tm ON tm.team_id=t.id WHERE tm.user_id=$1 ORDER BY t.created_at,t.id`, userID)
	if err != nil {
		return nil, err
	}
	return s.collectTeams(ctx, rows)
}

func (s *Store) CreateTeamWithMembers(ctx context.Context, name, discipline string, captain model.ID, members []model.ID) (*model.Team, error) {
	var id model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO teams(name, discipline, captain_user_id) VALUES ($1,$2,$3) RETURNING id`, name, discipline, captain).Scan(&id); err != nil {
			return err
		}
		all := append([]model.ID{captain}, members...)
		var valid int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = ANY($1) AND role='USER' AND status='ACTIVE'`, all).Scan(&valid); err != nil {
			return err
		}
		uniq := map[model.ID]bool{}
		for _, m := range all {
			uniq[m] = true
		}
		if valid != len(uniq) {
			return model.Err(422, "INVALID_MEMBERS", "Все участники должны быть активными пользователями без роли администратора")
		}
		seen := map[model.ID]bool{captain: true}
		if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, id, captain, discipline); err != nil {
			return err
		}
		for _, m := range members {
			if seen[m] {
				continue
			}
			seen[m] = true
			if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, id, m, discipline); err != nil {
				if isUnique(err) || isFK(err) {
					return ErrConflict
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTeam(ctx, id)
}
