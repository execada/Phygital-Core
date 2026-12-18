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
	trim(r.first_name || ' ' || r.last_name), i.kind, i.status, i.created_at, i.responded_at`

func scanInvitation(row pgx.Row) (*model.Invitation, error) {
	var v model.Invitation
	err := row.Scan(&v.ID, &v.TeamID, &v.TeamName, &v.Discipline, &v.SenderID, &v.SenderName,
		&v.RecipientID, &v.RecipientName, &v.Kind, &v.Status, &v.CreatedAt, &v.RespondedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &v, nil
}

func (s *Store) CreateInvitation(ctx context.Context, teamID, senderID, recipientID model.ID) (*model.Invitation, error) {
	return s.createRecruitment(ctx, teamID, senderID, recipientID, false)
}

func (s *Store) CreateJoinRequest(ctx context.Context, teamID, playerID model.ID) (*model.Invitation, error) {
	return s.createRecruitment(ctx, teamID, playerID, 0, true)
}

func (s *Store) createRecruitment(ctx context.Context, teamID, senderID, recipientID model.ID, request bool) (*model.Invitation, error) {
	var invID model.ID
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var captain model.ID
		var teamName, discipline string
		if err := tx.QueryRow(ctx, `SELECT captain_user_id, name, discipline FROM teams WHERE id=$1 FOR UPDATE`, teamID).Scan(&captain, &teamName, &discipline); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return model.Err(404, "TEAM_NOT_FOUND", "Команда не найдена. Обновите список команд")
			}
			return err
		}
		player, kind := recipientID, "invitation"
		if request {
			player, recipientID, kind = senderID, captain, "join_request"
		} else if captain != senderID {
			return model.Err(403, "NOT_TEAM_CAPTAIN", "Приглашать участников может только капитан команды")
		}
		name, err := recruitmentPlayer(ctx, tx, teamID, player)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO team_invitations(team_id, sender_id, recipient_id, kind)
			VALUES ($1,$2,$3,$4) RETURNING id`, teamID, senderID, recipientID, kind).Scan(&invID)
		if err != nil {
			if isUnique(err) {
				return model.Err(409, "INVITATION_EXISTS", "Приглашение или заявка уже ожидает ответа")
			}
			return err
		}
		title := "Приглашение в команду"
		message := "Капитан команды «" + teamName + "» приглашает вас в состав. Дисциплина: " + discipline + "."
		if request {
			title = "Заявка в команду"
			message = name + " хочет вступить в команду «" + teamName + "»."
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'team_invitation',$2,$3,$4)`, recipientID, title, message, invID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetInvitation(ctx, invID)
}

func recruitmentPlayer(ctx context.Context, tx pgx.Tx, teamID, playerID model.ID) (string, error) {
	var name, role, status string
	var member bool
	err := tx.QueryRow(ctx, `SELECT trim(first_name || ' ' || last_name), role, status,
		EXISTS(SELECT 1 FROM team_members WHERE team_id=$1 AND user_id=$2)
		FROM users WHERE id=$2`, teamID, playerID).Scan(&name, &role, &status, &member)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", model.Err(404, "RECIPIENT_NOT_FOUND", "Игрок не найден. Повторите поиск")
	}
	if err != nil {
		return "", err
	}
	if role == string(model.RoleAdmin) {
		return "", model.Err(409, "ADMIN_CANNOT_JOIN", "Администратор не может состоять в игровом составе")
	}
	if status != string(model.UserActive) {
		return "", model.Err(409, "USER_BLOCKED", "Пользователь заблокирован")
	}
	if member {
		return "", model.Err(409, "ALREADY_MEMBER", "Пользователь уже состоит в этой команде")
	}
	return name, nil
}

// Lock the team before its recruitment records to serialize roster changes and captain transfers.
func lockRecruitmentTeam(ctx context.Context, tx pgx.Tx, invitationID model.ID) error {
	var id model.ID
	err := tx.QueryRow(ctx, `SELECT t.id FROM teams t JOIN team_invitations i ON i.team_id=t.id
		WHERE i.id=$1 FOR UPDATE OF t`, invitationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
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
	rows, err := s.DB.Query(ctx, `SELECT `+invitationColumns+` `+base+` ORDER BY i.created_at DESC, i.id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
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
		if err := lockRecruitmentTeam(ctx, tx, invID); err != nil {
			return err
		}
		var recipient, teamID, sender, captain model.ID
		var status, kind string
		var teamName, discipline string
		err := tx.QueryRow(ctx, `SELECT i.recipient_id, i.team_id, i.sender_id, i.status, i.kind, t.name, t.discipline, t.captain_user_id
			FROM team_invitations i JOIN teams t ON t.id=i.team_id WHERE i.id=$1 FOR UPDATE OF i`, invID).
			Scan(&recipient, &teamID, &sender, &status, &kind, &teamName, &discipline, &captain)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if recipient != userID || (kind == "join_request" && captain != userID) {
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
			player := recipient
			if kind == "join_request" {
				player = sender
			}
			if _, err := recruitmentPlayer(ctx, tx, teamID, player); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO team_members(team_id, user_id, discipline) VALUES ($1,$2,$3)`, teamID, player, discipline); err != nil {
				if isUnique(err) {
					return model.Err(409, "ALREADY_MEMBER", "Пользователь уже состоит в этой команде")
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
		title := "Ответ на приглашение"
		if kind == "join_request" {
			title = "Ответ на заявку в команду"
			text = "Капитан отклонил вашу заявку в команду «" + teamName + "»."
			if accept {
				text = "Капитан принял вашу заявку в команду «" + teamName + "»."
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'invitation_result',$2,$3,$4)`, sender, title, text, invID)
		return err
	})
}

func (s *Store) CancelInvitation(ctx context.Context, invID, userID model.ID) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockRecruitmentTeam(ctx, tx, invID); err != nil {
			return err
		}
		var teamID, recipient, sender model.ID
		var status, kind string
		var teamName string
		err := tx.QueryRow(ctx, `SELECT i.team_id, i.recipient_id, i.sender_id, i.status, i.kind, t.name
			FROM team_invitations i JOIN teams t ON t.id=i.team_id WHERE i.id=$1 FOR UPDATE OF i`, invID).
			Scan(&teamID, &recipient, &sender, &status, &kind, &teamName)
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
		if (kind == "join_request" && sender != userID) || (kind == "invitation" && captain != userID) {
			return model.Err(403, "CANNOT_CANCEL", "У вас нет прав на отмену")
		}
		if status != "pending" {
			return model.Err(409, "INVITATION_ALREADY_PROCESSED", "Приглашение уже обработано")
		}
		if _, err := tx.Exec(ctx, `UPDATE team_invitations SET status='cancelled', responded_at=now() WHERE id=$1`, invID); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at, now()) WHERE invitation_id=$1`, invID)
		title, text := "Приглашение отменено", "Капитан команды «"+teamName+"» отменил приглашение."
		if kind == "join_request" {
			title, text = "Заявка отозвана", "Игрок отозвал заявку в команду «"+teamName+"»."
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id, type, title, message, invitation_id)
			VALUES ($1,'invitation_result',$2,$3,$4)`, recipient, title, text, invID)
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
