package store

import (
	"context"
	"testing"

	"github.com/phygitalcore/backend/internal/model"
)

func TestConcurrentAdminRemovalKeepsOneActiveAdmin(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	first, err := s.CreateUser(ctx, "admin-first@example.invalid", "unused", "First", "Admin", model.RoleAdmin, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateUser(ctx, "admin-second@example.invalid", "unused", "Second", "Admin", model.RoleAdmin, true)
	if err != nil {
		t.Fatal(err)
	}
	start, results := make(chan struct{}), make(chan error, 2)
	go func() {
		<-start
		results <- s.DeleteUser(ctx, first.ID)
	}()
	go func() {
		<-start
		_, err := s.AdminUpdateUser(ctx, second.ID, second.FirstName, second.LastName, second.Email, "", "", "", "", "", model.RoleAdmin, model.UserBlocked)
		results <- err
	}()
	close(start)
	conflicts := 0
	for i := 0; i < 2; i++ {
		if err := <-results; hasCode(err, "LAST_ADMIN") {
			conflicts++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	var active int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users WHERE role='ADMIN' AND status='ACTIVE'`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 || conflicts != 1 {
		t.Fatalf("active=%d conflicts=%d", active, conflicts)
	}
}
