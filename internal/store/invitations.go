package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/phygitalcore/backend/internal/model"
)

const invitationColumns = `i.id, i.team_id, t.name, t.discipline, i.sender_id,
	trim(s.first_name || ' ' || s.last_name), i.recipient_id,
	trim(r.first_name || ' ' || r.last_name), i.status, i.created_at, i.responded_at`

func scanInvitation(row pgx.Row) (*model.Invitation, error) {
	var v model.Invitation
	err := row.Scan(&v.ID, &v.TeamID, &v.TeamName, &v.Discipline, &v.SenderID, &v.SenderName,
		&v.RecipientID, &v.RecipientName, &v.Status, &v.CreatedAt, &v.RespondedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &v, nil
}

func (s *Store) CreateInvitation(ctx context.Context, teamID, senderID, recipientID model.ID) (*model.Invitation, error) {
	var invID model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var captain model.ID
		var teamName, discipline string
		if err := tx.QueryRow(ctx, `SELECT captain_user_id, name, discipline FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&captain, &teamName, &discipline); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if captain != senderID {
			return model.Err(403, "NOT_TEAM_CAPTAIN", "Приглашать участников может только капитан команды")
		}
		var recipientName, recipientRole, recipientStatus string
		if err := tx.QueryRow(ctx, `SELECT trim(first_name || ' ' || last_name), role, status FROM users WHERE id=$1`, recipientID).Scan(&recipientName, &recipientRole, &recipientStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if recipientRole == string(model.RoleAdmin) {
			return model.Err(409, "ADMIN_CANNOT_JOIN", "Администратор не может состоять в игровом составе")
		}
		if recipientStatus != string(model.UserActive) {
			return model.Err(409, "USER_BLOCKED", "Пользователь заблокирован")
		}
		var isMember bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id=$1 AND user_id=$2)`, teamID, recipientID).Scan(&isMember); err != nil {
			return err
		}
		if isMember {
			return model.Err(409, "ALREADY_MEMBER", "Пользователь уже состоит в этой команде")
		}
		var sameDiscipline bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_members WHERE user_id=$1 AND discipline=$2)`, recipientID, discipline).Scan(&sameDiscipline); err != nil {
			return err
		}
		if sameDiscipline {
			return model.Err(409, "DISCIPLINE_CONFLICT", "Пользователь уже состоит в команде по этой дисциплине")
		}
		err := tx.QueryRow(ctx, `INSERT INTO team_invitations(team_id, sender_id, recipient_id) VALUES ($1,$2,$3) RETURNING id`, teamID, senderID, recipientID).Scan(&invID)
		if err != nil {
			if isUnique(err) {
				return model.Err(409, "INVITATION_EXISTS", "Активное приглашение уже отправлено")
			}
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'team_invitation','Приглашение в команду',$2,$3)`,
			recipientID, "Капитан команды «"+teamName+"» приглашает вас в состав. Дисциплина: "+discipline+".", invID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetInvitation(ctx, invID)
}

func (s *Store) GetInvitation(ctx context.Context, id model.ID) (*model.Invitation, error) {
	return scanInvitation(s.DB.QueryRow(ctx, `SELECT `+invitationColumns+`
		FROM team_invitations i
		JOIN teams t ON t.id=i.team_id
		JOIN users s ON s.id=i.sender_id
		JOIN users r ON r.id=i.recipient_id
		WHERE i.id=$1`, id))
}

func (s *Store) ListInvitations(ctx context.Context, userID model.ID, box, status string, page, limit int, isAdmin bool) (*model.List[model.Invitation], error) {
	page, limit, offset := normalizePage(page, limit)
	where := `WHERE 1=1`
	args := []any{}
	if !isAdmin {
		if box == "outgoing" {
			args = append(args, userID)
			where += ` AND i.sender_id=$` + itoa(len(args))
		} else {
			args = append(args, userID)
			where += ` AND i.recipient_id=$` + itoa(len(args))
		}
	}
	if status != "" {
		args = append(args, status)
		where += ` AND i.status=$` + itoa(len(args))
	}
	base := `FROM team_invitations i
		JOIN teams t ON t.id=i.team_id
		JOIN users s ON s.id=i.sender_id
		JOIN users r ON r.id=i.recipient_id ` + where
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) `+base, args...).Scan(&total); err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.Query(ctx, `SELECT `+invitationColumns+` `+base+` ORDER BY i.created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Invitation{}
	for rows.Next() {
		v, err := scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *v)
	}
	return &model.List[model.Invitation]{Items: items, Meta: model.PageMeta{Total: total, Page: page, Limit: limit}}, rows.Err()
}

func (s *Store) RespondInvitation(ctx context.Context, invID, userID model.ID, accept bool) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var recipient, teamID, sender model.ID
		var status string
		var teamName, discipline string
		err := tx.QueryRow(ctx, `SELECT i.recipient_id, i.team_id, i.sender_id, i.status, t.name, t.discipline
			FROM team_invitations i JOIN teams t ON t.id=i.team_id WHERE i.id=$1 FOR UPDATE OF i`, invID).
			Scan(&recipient, &teamID, &sender, &status, &teamName, &discipline)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if recipient != userID {
			return model.Err(403, "NOT_INVITATION_RECIPIENT", "Ответить на приглашение может только его получатель")
		}
		if status != "pending" {
			return model.Err(409, "INVITATION_ALREADY_PROCESSED", "Приглашение уже обработано")
		}
		newStatus := "declined"
		if accept {
			newStatus = "accepted"
		}
		if _, err := tx.Exec(ctx, `UPDATE team_invitations SET status=$2, responded_at=now() WHERE id=$1`, invID, newStatus); err != nil {
			return err
		}
		if accept {
			if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, teamID, userID, discipline); err != nil {
				if isUnique(err) {
					return model.Err(409, "DISCIPLINE_CONFLICT", "Вы уже состоите в команде по этой дисциплине")
				}
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE teams SET updated_at=now() WHERE id=$1`, teamID); err != nil {
				return err
			}
		}
		_, _ = tx.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at, now()) WHERE invitation_id=$1 AND user_id=$2`, invID, recipient)
		text := "Пользователь отклонил приглашение в команду «" + teamName + "»."
		if accept {
			text = "Пользователь принял приглашение и вступил в команду «" + teamName + "»."
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'invitation_result','Ответ на приглашение',$2,$3)`, sender, text, invID)
		return err
	})
}

func (s *Store) CancelInvitation(ctx context.Context, invID, userID model.ID) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var teamID, recipient model.ID
		var status string
		var teamName string
		err := tx.QueryRow(ctx, `SELECT i.team_id, i.recipient_id, i.status, t.name
			FROM team_invitations i JOIN teams t ON t.id=i.team_id WHERE i.id=$1 FOR UPDATE OF i`, invID).
			Scan(&teamID, &recipient, &status, &teamName)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var captain model.ID
		if err := tx.QueryRow(ctx, `SELECT captain_user_id FROM teams WHERE id=$1`, teamID).Scan(&captain); err != nil {
			return err
		}
		if captain != userID {
			return model.Err(403, "NOT_TEAM_CAPTAIN", "Отменить приглашение может только капитан команды")
		}
		if status != "pending" {
			return model.Err(409, "INVITATION_ALREADY_PROCESSED", "Приглашение уже обработано")
		}
		if _, err := tx.Exec(ctx, `UPDATE team_invitations SET status='cancelled', responded_at=now() WHERE id=$1`, invID); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at, now()) WHERE invitation_id=$1`, invID)
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'invitation_result','Приглашение отменено',$2,$3)`,
			recipient, "Капитан команды «"+teamName+"» отменил приглашение.", invID)
		return err
	})
}

func (s *Store) PendingInvitationsOfTeam(ctx context.Context, teamID model.ID) ([]model.Invitation, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+invitationColumns+`
		FROM team_invitations i
		JOIN teams t ON t.id=i.team_id
		JOIN users s ON s.id=i.sender_id
		JOIN users r ON r.id=i.recipient_id
		WHERE i.team_id=$1 AND i.status='pending' ORDER BY i.created_at DESC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Invitation{}
	for rows.Next() {
		v, err := scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (s *Store) InvitationCount(ctx context.Context, status string) (int, error) {
	var n int
	q := `SELECT count(*) FROM team_invitations`
	args := []any{}
	if strings.TrimSpace(status) != "" {
		q += ` WHERE status=$1`
		args = append(args, status)
	}
	err := s.DB.QueryRow(ctx, q, args...).Scan(&n)
	return n, err
}
