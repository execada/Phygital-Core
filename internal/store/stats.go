package store

import (
	"context"
	"time"

	"github.com/phygitalcore/backend/internal/model"
)

func (s *Store) Stats(ctx context.Context, from, to time.Time, tz string) (*model.Stats, error) {
	var c model.StatsCards
	err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM teams WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM tournaments WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM tournament_applications WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM tournament_applications WHERE status='APPROVED' AND decided_at >= $1 AND decided_at < $2),
		(SELECT count(*) FROM team_invitations WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM feedback WHERE created_at >= $1 AND created_at < $2),
		(SELECT count(*) FROM admin_logs WHERE created_at >= $1 AND created_at < $2)`,
		from, to).Scan(&c.NewUsers, &c.Teams, &c.Tournaments, &c.Applications, &c.ApprovedApplications, &c.Invitations, &c.Feedback, &c.AdminActions)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	fromDate := from.In(loc).Format("2006-01-02")
	toDate := to.Add(-time.Second).In(loc).Format("2006-01-02")
	rows, err := s.DB.Query(ctx, `WITH days AS (
			SELECT generate_series($1::date, $2::date, interval '1 day')::date AS d
		),
		u AS (SELECT (created_at AT TIME ZONE $3)::date d, count(*) c FROM users WHERE created_at >= $4 AND created_at < $5 GROUP BY 1),
		t AS (SELECT (created_at AT TIME ZONE $3)::date d, count(*) c FROM teams WHERE created_at >= $4 AND created_at < $5 GROUP BY 1),
		i AS (SELECT (created_at AT TIME ZONE $3)::date d, count(*) c FROM team_invitations WHERE created_at >= $4 AND created_at < $5 GROUP BY 1),
		f AS (SELECT (created_at AT TIME ZONE $3)::date d, count(*) c FROM feedback WHERE created_at >= $4 AND created_at < $5 GROUP BY 1),
		a AS (SELECT (created_at AT TIME ZONE $3)::date d, count(DISTINCT user_id) c FROM analytics_events
			WHERE created_at >= $4 AND created_at < $5 AND user_id IS NOT NULL GROUP BY 1)
		SELECT to_char(days.d,'YYYY-MM-DD'), coalesce(u.c,0), coalesce(t.c,0), coalesce(i.c,0), coalesce(f.c,0), coalesce(a.c,0)
		FROM days
		LEFT JOIN u ON u.d=days.d
		LEFT JOIN t ON t.d=days.d
		LEFT JOIN i ON i.d=days.d
		LEFT JOIN f ON f.d=days.d
		LEFT JOIN a ON a.d=days.d
		ORDER BY days.d`,
		fromDate, toDate, tz, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chart := []model.StatsPoint{}
	for rows.Next() {
		var p model.StatsPoint
		if err := rows.Scan(&p.Date, &p.Users, &p.Teams, &p.Invitations, &p.Feedback, &p.Activity); err != nil {
			return nil, err
		}
		chart = append(chart, p)
	}
	return &model.Stats{From: from, To: to, Cards: c, Chart: chart}, rows.Err()
}
