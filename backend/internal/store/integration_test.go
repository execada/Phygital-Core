package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("REQUIRE_TEST_DATABASE") == "1" {
			t.Fatal("integration tests require a disposable PostgreSQL 16 database")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if !isDisposableTestDSN(dsn) {
		t.Fatal("TEST_DATABASE_URL must target a local phygital_test database with only sslmode=disable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot open test database")
	}
	t.Cleanup(s.Close)
	var database string
	var version int
	if err := s.DB.QueryRow(ctx, `SELECT current_database(), current_setting('server_version_num')::int`).Scan(&database, &version); err != nil || database != "phygital_test" || version/10000 != 16 {
		t.Fatal("expected a reachable PostgreSQL 16 phygital_test database")
	}
	var citextReady bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_extension e JOIN pg_namespace n ON n.oid=e.extnamespace WHERE e.extname='citext' AND n.nspname='public')`).Scan(&citextReady); err != nil || !citextReady {
		t.Fatal("provision citext in public on the disposable database before running tests")
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	schema := "test_" + hex.EncodeToString(raw[:])
	if _, err := s.DB.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("create temporary test schema: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := s.DB.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Errorf("drop temporary test schema: %v", err)
		}
	})
	config := s.DB.Config()
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("cannot open isolated test schema")
	}
	isolated := &Store{DB: pool}
	t.Cleanup(isolated.Close)
	if err := isolated.Migrate(ctx); err != nil {
		t.Fatalf("migrate isolated test schema: %v", err)
	}
	return isolated
}

func isDisposableTestDSN(dsn string) bool {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Path != "/phygital_test" || u.Fragment != "" || u.User == nil || strings.Contains(u.Host, ",") {
		return false
	}
	if u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return false
	}
	return u.Port() != "" && u.RawQuery == "sslmode=disable"
}

func TestDisposableTestDSN(t *testing.T) {
	const safe = "postgres://fixture:fixture@127.0.0.1:5432/phygital_test?sslmode=disable"
	if !isDisposableTestDSN(safe) {
		t.Fatal("rejected loopback fixture")
	}
	for _, bad := range []string{
		strings.Replace(safe, "127.0.0.1", "database.invalid", 1),
		strings.Replace(safe, "phygital_test", "phygital", 1),
		safe + "&search_path=public", safe + "&host=database.invalid", "service=prod",
	} {
		if isDisposableTestDSN(bad) {
			t.Fatal("accepted unsafe fixture")
		}
	}
}

func newUser(t *testing.T, s *Store, email string) *model.UserPrivate {
	t.Helper()
	hash, _ := security.HashPassword("Test12345!")
	u, err := s.CreateUser(context.Background(), email, hash, "Тест", "Пользователь", model.RoleUser, true)
	if err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return u
}

func newTournament(t *testing.T, s *Store, maxTeams, teamSize int) *model.Tournament {
	t.Helper()
	start := time.Now().Add(48 * time.Hour)
	in := model.TournamentInput{
		Name:             "Тестовый турнир",
		Discipline:       "Киберспорт",
		City:             "Москва",
		ShortDescription: "Описание",
		StartAt:          model.FlexTime{Time: start},
		EndAt:            model.FlexTime{Time: start.Add(24 * time.Hour)},
		TeamSize:         teamSize,
		MaxTeams:         maxTeams,
	}
	tr, err := s.CreateTournament(context.Background(), in, time.Local)
	if err != nil {
		t.Fatalf("create tournament: %v", err)
	}
	return tr
}

func hasCode(err error, code string) bool {
	var appErr *model.Error
	return errors.As(err, &appErr) && appErr.Code == code
}

func TestMultipleTeamsInSameDiscipline(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := newUser(t, s, "disc@example.com")

	if _, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTeam(ctx, "Beta", "Киберспорт", u.ID); err != nil {
		t.Fatalf("same discipline must be allowed: %v", err)
	}
	if _, err := s.CreateTeam(ctx, "Gamma", "Фиджитал-спорт", u.ID); err != nil {
		t.Fatalf("other discipline must be allowed: %v", err)
	}
}

func TestInvitationFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain@example.com")
	player := newUser(t, s, "player@example.com")

	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := s.CreateInvitation(ctx, team.ID, captain.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, team.ID, captain.ID, player.ID); !hasCode(err, "INVITATION_EXISTS") {
		t.Fatalf("expected INVITATION_EXISTS, got %v", err)
	}
	if err := s.RespondInvitation(ctx, inv.ID, player.ID, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.MemberCount(ctx, team.ID); n != 2 {
		t.Fatalf("expected 2 members, got %d", n)
	}
	if err := s.RespondInvitation(ctx, inv.ID, player.ID, true); !hasCode(err, "INVITATION_ALREADY_PROCESSED") {
		t.Fatalf("expected already processed, got %v", err)
	}
}

func TestMaxTeamsOnApproval(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u1 := newUser(t, s, "one@example.com")
	u2 := newUser(t, s, "two@example.com")
	tr := newTournament(t, s, 1, 1)

	team1, err := s.CreateTeam(ctx, "First", "Киберспорт", u1.ID)
	if err != nil {
		t.Fatal(err)
	}
	team2, err := s.CreateTeam(ctx, "Second", "Киберспорт", u2.ID)
	if err != nil {
		t.Fatal(err)
	}
	app1, err := s.CreateApplication(ctx, team1.ID, tr.ID, u1.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	app2, err := s.CreateApplication(ctx, team2.ID, tr.ID, u2.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateApplication(ctx, team2.ID, tr.ID, u2.ID, ""); !hasCode(err, "APPLICATION_EXISTS") {
		t.Fatalf("expected APPLICATION_EXISTS, got %v", err)
	}
	if _, err := s.UpdateApplicationStatus(ctx, app1.ID, model.ApplicationApproved); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateApplicationStatus(ctx, app2.ID, model.ApplicationApproved); !hasCode(err, "TOURNAMENT_FULL") {
		t.Fatalf("expected TOURNAMENT_FULL, got %v", err)
	}
}

func TestTeamSizeValidation(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := newUser(t, s, "size@example.com")
	tr := newTournament(t, s, 4, 5)
	team, err := s.CreateTeam(ctx, "Solo", "Киберспорт", u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateApplication(ctx, team.ID, tr.ID, u.ID, ""); !hasCode(err, "TEAM_SIZE_MISMATCH") {
		t.Fatalf("expected TEAM_SIZE_MISMATCH, got %v", err)
	}
}

func TestDeleteCaptainCascades(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "cap2@example.com")
	player := newUser(t, s, "pl2@example.com")
	tr := newTournament(t, s, 5, 1)

	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, team.ID, captain.ID, player.ID); err != nil {
		t.Fatal(err)
	}
	app, err := s.CreateApplication(ctx, team.ID, tr.ID, captain.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, captain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTeam(ctx, team.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("team must be deleted with captain, got %v", err)
	}
	if _, err := s.GetApplication(ctx, app.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("application must be deleted with team, got %v", err)
	}
	if _, err := s.GetUserByID(ctx, player.ID); err != nil {
		t.Fatalf("player must survive: %v", err)
	}
}

func TestAssignCaptainRequiresMember(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "cap3@example.com")
	outsider := newUser(t, s, "out3@example.com")
	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignCaptain(ctx, team.ID, outsider.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStatsChartLength(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	newUser(t, s, "stat1@example.com")
	newUser(t, s, "stat2@example.com")
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	from := to.AddDate(0, 0, -7)
	st, err := s.Stats(ctx, from, to, "Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Chart) != 7 {
		t.Fatalf("expected 7 chart points, got %d", len(st.Chart))
	}
	if st.Cards.NewUsers < 2 {
		t.Fatalf("expected at least 2 new users, got %d", st.Cards.NewUsers)
	}
}
