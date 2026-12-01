package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

const tournamentColumns = `id, public_number, name, discipline, format, city, venue, short_description, description,
	start_at, end_at, registration_ends_at, image_url, rules, team_size, max_teams,
	organizer_name, organizer_url, prize, history, winner_team_id, created_at, updated_at`

func scanTournament(row pgx.Row, loc *time.Location) (*model.Tournament, error) {
	var t model.Tournament
	var rules []byte
	err := row.Scan(&t.ID, &t.PublicNumber, &t.Name, &t.Discipline, &t.Format, &t.City, &t.Venue,
		&t.ShortDescription, &t.Description, &t.StartAt, &t.EndAt, &t.RegistrationEndsAt,
		&t.ImageURL, &rules, &t.TeamSize, &t.MaxTeams, &t.OrganizerName, &t.OrganizerURL,
		&t.Prize, &t.History, &t.WinnerTeamID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t.Rules = []string{}
	_ = json.Unmarshal(rules, &t.Rules)
	t.Stages = []model.Stage{}
	t.Gallery = []string{}
	t.Status = model.TournamentStatus(time.Now().In(loc), t.StartAt.In(loc), t.EndAt.In(loc))
	return &t, nil
}

func (s *Store) CreateTournament(ctx context.Context, in model.TournamentInput, loc *time.Location) (*model.Tournament, error) {
	var id model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('tournament_public_seq')`).Scan(&seq); err != nil {
			return err
		}
		publicNumber := fmt.Sprintf("PC-%d-%06d", in.StartAt.Time.In(loc).Year(), seq)
		rules, _ := json.Marshal(in.Rules)
		err := tx.QueryRow(ctx, `INSERT INTO tournaments(public_number, name, discipline, format, city, venue,
			short_description, description, start_at, end_at, registration_ends_at, image_url, rules,
			team_size, max_teams, organizer_name, organizer_url, prize, history, winner_team_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
			publicNumber, in.Name, in.Discipline, in.Format, in.City, in.Venue, in.ShortDescription, in.Description,
			in.StartAt.Time, in.EndAt.Time, flexAny(in.RegistrationEndsAt), in.ImageURL, rules, in.TeamSize, in.MaxTeams,
			in.OrganizerName, in.OrganizerURL, in.Prize, in.History, in.WinnerTeamID).Scan(&id)
		if err != nil {
			return err
		}
		return replaceDetails(ctx, tx, id, toStages(in.Stages), in.Gallery)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTournament(ctx, id, loc)
}

func flexAny(f *model.FlexTime) any {
	if f == nil || f.IsZero() {
		return nil
	}
	return f.Time
}

func toStages(in []model.StageInput) []model.Stage {
	out := make([]model.Stage, 0, len(in))
	for _, s := range in {
		out = append(out, s.ToStage())
	}
	return out
}

func replaceDetails(ctx context.Context, tx pgx.Tx, id model.ID, stages []model.Stage, gallery []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM tournament_stages WHERE tournament_id=$1`, id); err != nil {
		return err
	}
	for _, st := range stages {
		if st.Position < 1 || st.Position > 3 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tournament_stages(tournament_id, position, title, description, start_at, end_at)
			VALUES ($1,$2,$3,$4,$5,$6)`, id, st.Position, st.Title, st.Description, st.StartAt, st.EndAt); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tournament_gallery WHERE tournament_id=$1`, id); err != nil {
		return err
	}
	for i, url := range gallery {
		if strings.TrimSpace(url) == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tournament_gallery(tournament_id, url, position) VALUES ($1,$2,$3)`, id, url, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetTournament(ctx context.Context, id model.ID, loc *time.Location) (*model.Tournament, error) {
	t, err := scanTournament(s.DB.QueryRow(ctx, `SELECT `+tournamentColumns+` FROM tournaments WHERE id=$1`, id), loc)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT position, title, description, start_at, end_at FROM tournament_stages WHERE tournament_id=$1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st model.Stage
		if err := rows.Scan(&st.Position, &st.Title, &st.Description, &st.StartAt, &st.EndAt); err != nil {
			rows.Close()
			return nil, err
		}
		t.Stages = append(t.Stages, st)
	}
	rows.Close()
	grows, err := s.DB.Query(ctx, `SELECT url FROM tournament_gallery WHERE tournament_id=$1 ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer grows.Close()
	for grows.Next() {
		var u string
		if err := grows.Scan(&u); err != nil {
			return nil, err
		}
		t.Gallery = append(t.Gallery, u)
	}
	return t, grows.Err()
}

func (s *Store) ListTournaments(ctx context.Context, discipline, city, status, search string, page, limit int, loc *time.Location) (*model.List[model.Tournament], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if discipline != "" {
		args = append(args, discipline)
		where += ` AND discipline=$` + itoa(len(args))
	}
	if city != "" {
		args = append(args, city)
		where += ` AND city=$` + itoa(len(args))
	}
	if search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += ` AND (lower(name) LIKE $` + itoa(len(args)) + ` OR lower(short_description) LIKE $` + itoa(len(args)) + `)`
	}
	switch strings.ToUpper(status) {
	case "UPCOMING":
		where += ` AND now() < start_at`
	case "ONGOING":
		where += ` AND now() >= start_at AND now() <= end_at`
	case "FINISHED":
		where += ` AND now() > end_at`
	}
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM tournaments `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT `+tournamentColumns+` FROM tournaments `+where+`
		ORDER BY start_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Tournament{}
	for rows.Next() {
		t, err := scanTournament(rows, loc)
		if err != nil {
			return nil, err
		}
		items = append(items, *t)
	}
	return &model.List[model.Tournament]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) UpdateTournament(ctx context.Context, id model.ID, in model.TournamentInput, loc *time.Location) (*model.Tournament, error) {
	rules, _ := json.Marshal(in.Rules)
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE tournaments SET name=$2, discipline=$3, format=$4, city=$5, venue=$6,
			short_description=$7, description=$8, start_at=$9, end_at=$10, registration_ends_at=$11,
			image_url=$12, rules=$13, team_size=$14, max_teams=$15, organizer_name=$16, organizer_url=$17,
			prize=$18, history=$19, winner_team_id=$20, updated_at=now() WHERE id=$1`,
			id, in.Name, in.Discipline, in.Format, in.City, in.Venue, in.ShortDescription, in.Description,
			in.StartAt.Time, in.EndAt.Time, flexAny(in.RegistrationEndsAt), in.ImageURL, rules, in.TeamSize, in.MaxTeams,
			in.OrganizerName, in.OrganizerURL, in.Prize, in.History, in.WinnerTeamID)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		return replaceDetails(ctx, tx, id, toStages(in.Stages), in.Gallery)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTournament(ctx, id, loc)
}

func (s *Store) DeleteTournament(ctx context.Context, id model.ID) error {
	ct, err := s.DB.Exec(ctx, `DELETE FROM tournaments WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ApprovedApplicationsCount(ctx context.Context, tournamentID model.ID) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM tournament_applications WHERE tournament_id=$1 AND status='APPROVED'`, tournamentID).Scan(&n)
	return n, err
}
