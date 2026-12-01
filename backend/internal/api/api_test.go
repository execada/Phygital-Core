package api

import (
	"testing"
	"time"

	"github.com/phygitalcore/backend/internal/config"
	"github.com/phygitalcore/backend/internal/model"
)

func TestPeriodRange(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Moscow")
	from, to, err := periodRange("30d", "", "", loc)
	if err != nil {
		t.Fatal(err)
	}
	if to.Sub(from) != 30*24*time.Hour {
		t.Fatalf("unexpected range: %v - %v", from, to)
	}
	if _, _, err := periodRange("custom", "2026-02-01", "2026-01-01", loc); err == nil {
		t.Fatal("expected invalid range error")
	}
}

func TestValidEmail(t *testing.T) {
	good := []string{"a@b.ru", "user.name+tag@example.com"}
	bad := []string{"", "a@", "@b.ru", "a b@c.ru", "a@b", "Name <a@b.ru>"}
	for _, v := range good {
		if !validEmail(v) {
			t.Fatalf("valid email rejected: %q", v)
		}
	}
	for _, v := range bad {
		if validEmail(v) {
			t.Fatalf("invalid email accepted: %q", v)
		}
	}
}

func TestValidateTournament(t *testing.T) {
	s := &Server{cfg: &config.Config{Disciplines: []string{"Киберспорт"}}}
	now := time.Now()
	in := model.TournamentInput{
		Name: "Test", Discipline: "Киберспорт", City: "Москва", ShortDescription: "desc",
		StartAt:  model.FlexTime{Time: now.Add(48 * time.Hour)},
		EndAt:    model.FlexTime{Time: now.Add(72 * time.Hour)},
		TeamSize: 5, MaxTeams: 8,
	}
	if f := s.validateTournament(&in); len(f) > 0 {
		t.Fatalf("unexpected errors: %v", f)
	}
	in.EndAt = model.FlexTime{Time: now.Add(24 * time.Hour)}
	if f := s.validateTournament(&in); f["endAt"] == "" {
		t.Fatal("expected endAt error")
	}
	in.MaxTeams = 0
	if f := s.validateTournament(&in); f["maxTeams"] == "" {
		t.Fatal("expected maxTeams error")
	}
}
