package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

const applicationColumns = `a.id, a.team_id, t.name, t.discipline, a.tournament_id, tr.name,
	a.captain_name, a.additional_info, a.status, a.created_at, a.updated_at, a.decided_at`

func scanApplication(row pgx.Row) (*model.Application, error) {
	var a model.Application
	err := row.Scan(&a.ID, &a.TeamID, &a.TeamName, &a.Discipline, &a.TournamentID, &a.TournamentName,
		&a.CaptainName, &a.AdditionalInfo, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.DecidedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (s *Store) CreateApplication(ctx context.Context, teamID, tournamentID, userID model.ID, info string) (*model.Application, error) {
	var id model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var captain model.ID
		if err := tx.QueryRow(ctx, `SELECT captain_user_id FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&captain); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if captain != userID {
			return model.Err(403, "NOT_TEAM_CAPTAIN", "Подать заявку может только капитан команды")
		}
		var tName, tDiscipline string
		var start, end time.Time
		var regEnds *time.Time
		var teamSize int
		if err := tx.QueryRow(ctx, `SELECT name, discipline, start_at, end_at, registration_ends_at, team_size
			FROM tournaments WHERE id=$1 FOR UPDATE`, tournamentID).Scan(&tName, &tDiscipline, &start, &end, &regEnds, &teamSize); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		now := time.Now()
		if now.After(start) {
			return model.Err(409, "TOURNAMENT_STARTED", "Турнир уже начался, заявки не принимаются")
		}
		if regEnds != nil && now.After(*regEnds) {
			return model.Err(409, "REGISTRATION_CLOSED", "Регистрация на турнир закрыта")
		}
		var members int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM team_members WHERE team_id=$1`, teamID).Scan(&members); err != nil {
			return err
		}
		if teamSize > 0 && members != teamSize {
			return model.Err(422, "TEAM_SIZE_MISMATCH", "В команде должно быть участников: "+itoa(teamSize)+", сейчас: "+itoa(members))
		}
		if err := checkApplicationOverlap(ctx, tx, tournamentID, teamID, 0); err != nil {
			return err
		}
		var captainName string
		if err := tx.QueryRow(ctx, `SELECT trim(first_name || ' ' || last_name) FROM users WHERE id=$1`, userID).Scan(&captainName); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO tournament_applications(team_id, tournament_id, captain_name, additional_info)
			VALUES ($1,$2,$3,$4) RETURNING id`, teamID, tournamentID, captainName, info).Scan(&id)
		if err != nil {
			if isUnique(err) {
				return model.Err(409, "APPLICATION_EXISTS", "Заявка этой команды на турнир уже существует")
			}
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO tournament_application_members(application_id, user_id)
			SELECT $1, user_id FROM team_members WHERE team_id=$2`, id, teamID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetApplication(ctx, id)
}

// Call with the tournament row locked so concurrent applications cannot reserve the same player.
func checkApplicationOverlap(ctx context.Context, tx pgx.Tx, tournamentID, teamID, applicationID model.ID) error {
	var conflict bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM tournament_applications a
		JOIN tournament_application_members entered ON entered.application_id=a.id
		WHERE a.tournament_id=$1 AND a.team_id<>$2 AND a.status IN ('NEW','APPROVED')
		AND entered.user_id IN (
			SELECT user_id FROM team_members WHERE $3::bigint=0 AND team_id=$2
			UNION ALL
			SELECT user_id FROM tournament_application_members WHERE application_id=$3
		))`, tournamentID, teamID, applicationID).Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return model.Err(409, "TOURNAMENT_ROSTER_OVERLAP", "Один или несколько игроков уже указаны в заявке другой команды на этот турнир")
	}
	return nil
}

func (s *Store) GetApplication(ctx context.Context, id model.ID) (*model.Application, error) {
	return scanApplication(s.DB.QueryRow(ctx, `SELECT `+applicationColumns+`
		FROM tournament_applications a
		JOIN teams t ON t.id=a.team_id
		JOIN tournaments tr ON tr.id=a.tournament_id
		WHERE a.id=$1`, id))
}

func (s *Store) ListApplications(ctx context.Context, tournamentID, teamID model.ID, status, search string, page, limit int, captainOf model.ID) (*model.List[model.Application], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if tournamentID != 0 {
		args = append(args, tournamentID)
		where += ` AND a.tournament_id=$` + itoa(len(args))
	}
	if teamID != 0 {
		args = append(args, teamID)
		where += ` AND a.team_id=$` + itoa(len(args))
	}
	if status != "" {
		args = append(args, status)
		where += ` AND a.status=$` + itoa(len(args))
	}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(t.name) LIKE $` + itoa(len(args)) + ` OR lower(tr.name) LIKE $` + itoa(len(args)) + ` OR lower(a.captain_name) LIKE $` + itoa(len(args)) + `)`
	}
	if captainOf != 0 {
		args = append(args, captainOf)
		where += ` AND t.captain_user_id=$` + itoa(len(args))
	}
	base := ` FROM tournament_applications a
		JOIN teams t ON t.id=a.team_id
		JOIN tournaments tr ON tr.id=a.tournament_id ` + where
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*)`+base, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT `+applicationColumns+base+` ORDER BY a.created_at DESC, a.id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Application{}
	for rows.Next() {
		a, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *a)
	}
	return &model.List[model.Application]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) UpdateApplicationStatus(ctx context.Context, id model.ID, status model.ApplicationStatus) (*model.Application, error) {
	var teamID model.ID
	var teamName, tournamentName string
	var captainID model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var current model.ApplicationStatus
		var tournamentID model.ID
		var maxTeams, teamSize int
		err := tx.QueryRow(ctx, `SELECT a.team_id, a.tournament_id, a.status, t.name, t.captain_user_id, tr.name, tr.max_teams, tr.team_size
			FROM tournament_applications a
			JOIN teams t ON t.id=a.team_id
			JOIN tournaments tr ON tr.id=a.tournament_id
			WHERE a.id=$1 FOR UPDATE OF a, tr`, id).Scan(&teamID, &tournamentID, &current, &teamName, &captainID, &tournamentName, &maxTeams, &teamSize)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current == status {
			return model.Err(409, "STATUS_UNCHANGED", "Заявка уже находится в этом статусе")
		}
		if status != model.ApplicationRejected {
			if err := checkApplicationOverlap(ctx, tx, tournamentID, teamID, id); err != nil {
				return err
			}
		}
		if status == model.ApplicationApproved {
			var members int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM tournament_application_members WHERE application_id=$1`, id).Scan(&members); err != nil {
				return err
			}
			if members != teamSize {
				return model.Err(409, "TEAM_SIZE_MISMATCH", "Состав заявки не соответствует текущему размеру команды. Требуется игроков: "+itoa(teamSize)+", в заявке: "+itoa(members))
			}
		}
		if status == model.ApplicationApproved && maxTeams > 0 {
			var approved int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM tournament_applications WHERE tournament_id=$1 AND status='APPROVED' AND id<>$2`, tournamentID, id).Scan(&approved); err != nil {
				return err
			}
			if approved >= maxTeams {
				return model.Err(409, "TOURNAMENT_FULL", "Достигнут лимит команд для этого турнира")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE tournament_applications SET status=$2, decided_at=now(), updated_at=now() WHERE id=$1`, id, status); err != nil {
			return err
		}
		title := "Заявка одобрена"
		msg := "Заявка команды «" + teamName + "» на турнир «" + tournamentName + "» одобрена."
		if status == model.ApplicationRejected {
			title = "Заявка отклонена"
			msg = "Заявка команды «" + teamName + "» на турнир «" + tournamentName + "» отклонена."
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, application_id)
			VALUES ($1,'system',$2,$3,$4)`, captainID, title, msg, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetApplication(ctx, id)
}
