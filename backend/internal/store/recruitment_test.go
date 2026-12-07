package store

import (
	"context"
	"testing"

	"github.com/phygitalcore/backend/internal/model"
)

func TestRecruitmentAcrossTeamsAndTournamentRoster(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain-a@example.com")
	other := newUser(t, s, "captain-b@example.com")
	player := newUser(t, s, "shared-player@example.com")
	first, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateTeam(ctx, "Beta", "Киберспорт", other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddMember(ctx, second.ID, player.ID); err != nil {
		t.Fatal(err)
	}

	invite, err := s.CreateInvitation(ctx, first.ID, captain.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateJoinRequest(ctx, first.ID, player.ID); !hasCode(err, "INVITATION_EXISTS") {
		t.Fatalf("expected pending record conflict, got %v", err)
	}
	if err := s.RespondInvitation(ctx, invite.ID, player.ID, false); err != nil {
		t.Fatal(err)
	}
	request, err := s.CreateJoinRequest(ctx, first.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if request.Kind != "join_request" || request.RecipientID != captain.ID {
		t.Fatalf("unexpected request: %+v", request)
	}
	if err := s.RespondInvitation(ctx, request.ID, player.ID, true); !hasCode(err, "NOT_INVITATION_RECIPIENT") {
		t.Fatalf("player cannot accept own request: %v", err)
	}
	if err := s.RespondInvitation(ctx, request.ID, captain.ID, true); err != nil {
		t.Fatal(err)
	}
	if member, err := s.IsMember(ctx, first.ID, player.ID); err != nil || !member {
		t.Fatalf("member=%v, err=%v", member, err)
	}

	tr := newTournament(t, s, 4, 2)
	app, err := s.CreateApplication(ctx, first.ID, tr.ID, captain.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveMember(ctx, first.ID, player.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateApplication(ctx, second.ID, tr.ID, other.ID, ""); !hasCode(err, "TOURNAMENT_ROSTER_OVERLAP") {
		t.Fatalf("submitted roster must still block overlap: %v", err)
	}
	if _, err := s.UpdateApplicationStatus(ctx, app.ID, model.ApplicationRejected); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateApplication(ctx, second.ID, tr.ID, other.ID, ""); err != nil {
		t.Fatal(err)
	}

	invite, err = s.CreateInvitation(ctx, first.ID, captain.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RespondInvitation(ctx, invite.ID, player.ID, true); err != nil {
		t.Fatal(err)
	}
}

func TestJoinRequestFollowsCaptain(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	old := newUser(t, s, "old-captain@example.com")
	current := newUser(t, s, "new-captain@example.com")
	player := newUser(t, s, "new-player@example.com")
	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddMember(ctx, team.ID, current.ID); err != nil {
		t.Fatal(err)
	}
	request, err := s.CreateJoinRequest(ctx, team.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignCaptain(ctx, team.ID, current.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RespondInvitation(ctx, request.ID, old.ID, true); !hasCode(err, "NOT_INVITATION_RECIPIENT") {
		t.Fatalf("old captain: %v", err)
	}
	items, err := s.ListNotifications(ctx, current.ID, NotificationsActive, 1, 20)
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("new captain's notifications: %+v, %v", items, err)
	}
	if err := s.RespondInvitation(ctx, request.ID, current.ID, false); err != nil {
		t.Fatal(err)
	}
}
