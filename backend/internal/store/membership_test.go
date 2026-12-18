package store

import (
	"context"
	"testing"

	"github.com/phygitalcore/backend/internal/model"
)

func TestMembershipsAcrossDisciplines(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain@qa.invalid")
	player := newUser(t, s, "player@qa.invalid")
	first, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateTeam(ctx, "Beta", "Гонки", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteNonCaptain(ctx, captain.ID); !hasCode(err, "CAPTAIN_TRANSFER_REQUIRED") {
		t.Fatalf("expected protected captain: %v", err)
	}
	inv, err := s.CreateInvitation(ctx, first.ID, captain.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	req, err := s.CreateJoinRequest(ctx, second.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RespondInvitation(ctx, inv.ID, player.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.RespondInvitation(ctx, req.ID, captain.ID, true); err != nil {
		t.Fatal(err)
	}
	teams, err := s.TeamsOfUser(ctx, player.ID)
	if err != nil || len(teams) != 2 || teams[0].Discipline != first.Discipline || teams[1].Discipline != second.Discipline || teams[0].MemberCount != 2 || teams[1].MemberCount != 2 {
		t.Fatalf("memberships: %+v %v", teams, err)
	}
	if deleted, err := s.LeaveTeam(ctx, first.ID, player.ID); err != nil || deleted {
		t.Fatalf("leave: %v %v", deleted, err)
	}
	teams, err = s.TeamsOfUser(ctx, player.ID)
	if err != nil || len(teams) != 1 || teams[0].ID != second.ID || teams[0].MemberCount != 2 {
		t.Fatalf("other membership: %+v %v", teams, err)
	}
}

func TestApprovalChecksSnapshotAgainstCurrentSize(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain@qa.invalid")
	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	tr := newTournament(t, s, 4, 1)
	app, err := s.CreateApplication(ctx, team.ID, tr.ID, captain.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE tournaments SET team_size=2 WHERE id=$1", tr.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.AddMember(ctx, team.ID, newUser(t, s, "player@qa.invalid").ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateApplicationStatus(ctx, app.ID, model.ApplicationApproved); !hasCode(err, "TEAM_SIZE_MISMATCH") {
		t.Fatalf("stale roster approved: %v", err)
	}
	current, err := s.GetApplication(ctx, app.ID)
	if err != nil || current.Status != app.Status {
		t.Fatalf("decision changed: %+v %v", current, err)
	}
	if _, err = s.UpdateApplicationStatus(ctx, app.ID, model.ApplicationRejected); err != nil {
		t.Fatal(err)
	}
}

func TestTeamCatalogStablePages(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain@qa.invalid")
	player := newUser(t, s, "player@qa.invalid")
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		if _, err := s.CreateTeamWithMembers(ctx, name, "Гонки", captain.ID, []model.ID{player.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec(ctx, "UPDATE teams SET created_at=now()"); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Gamma", "Beta", "Alpha"} {
		result, err := s.ListTeams(ctx, "", "гонки", i+1, 1)
		if err != nil || result.Meta.Total != 3 || len(result.Items) != 1 || result.Items[0].Name != name {
			t.Fatalf("page %d: %+v %v", i+1, result, err)
		}
		team := result.Items[0]
		if len(team.Members) != 2 || team.Members[0].UserID != captain.ID || !team.Members[0].Captain || team.Members[1].UserID != player.ID {
			t.Fatalf("wrong roster: %+v", team)
		}
	}
}
