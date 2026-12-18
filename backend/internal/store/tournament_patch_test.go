package store

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/phygitalcore/backend/internal/model"
)

func TestTournamentPatchPreservesDetailsAndRejectsStaleEditor(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	start := time.Now().Add(48 * time.Hour)
	deadline := model.FlexTime{Time: start.Add(-time.Hour)}
	in := model.TournamentInput{
		Name: "Fixture tournament", City: "Fixture city", Discipline: "Fixture discipline",
		ShortDescription: "Fixture description", StartAt: model.FlexTime{Time: start},
		EndAt: model.FlexTime{Time: start.Add(time.Hour)}, RegistrationEndsAt: &deadline,
		TeamSize: 5, MaxTeams: 16, Prize: "Prize", History: "History", OrganizerName: "Organizer",
		Stages: []model.StageInput{{Position: 1, Title: "Stage"}}, Gallery: []string{"/uploads/z.png", "/uploads/a.png"},
	}
	before, err := s.CreateTournament(ctx, in, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	patch := map[string]json.RawMessage{"name": json.RawMessage(`"New name"`)}
	validate := func(*model.TournamentInput) map[string]string { return nil }
	after, err := s.PatchTournament(ctx, before.ID, &before.UpdatedAt, patch, time.UTC, validate)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := s.GetTournament(ctx, before.ID, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, reloaded) || reloaded.Name != "New name" || reloaded.Prize != before.Prize ||
		reloaded.History != before.History || reloaded.OrganizerName != before.OrganizerName ||
		!reflect.DeepEqual(reloaded.RegistrationEndsAt, before.RegistrationEndsAt) ||
		!reflect.DeepEqual(reloaded.Stages, before.Stages) || !reflect.DeepEqual(reloaded.Gallery, before.Gallery) {
		t.Fatal("partial edit changed other tournament data")
	}
	if _, err := s.PatchTournament(ctx, before.ID, &before.UpdatedAt, patch, time.UTC, validate); !hasCode(err, "TOURNAMENT_CONFLICT") {
		t.Fatalf("stale editor: %v", err)
	}
	clear := map[string]json.RawMessage{"registrationEndsAt": json.RawMessage(`null`), "gallery": json.RawMessage(`[]`)}
	cleared, err := s.PatchTournament(ctx, before.ID, &after.UpdatedAt, clear, time.UTC, validate)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.RegistrationEndsAt != nil || len(cleared.Gallery) != 0 || !reflect.DeepEqual(cleared.Stages, before.Stages) {
		t.Fatal("explicit removal did not preserve other details")
	}
}
