package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/phygitalcore/backend/internal/security"
)

func TestEmailChangeCodeFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := newUser(t, s, "old@example.com")
	other := newUser(t, s, "other@example.com")
	const target = "new@example.com"
	const code = "012345"
	hash := security.HashCode(code)
	if err := s.RequestEmailChange(ctx, u, other.Email, hash, time.Minute); !hasCode(err, "EMAIL_TAKEN") {
		t.Fatalf("expected EMAIL_TAKEN, got %v", err)
	}
	if err := s.IssueCode(ctx, u.Email, u.ID, "reset_password", hash, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestEmailChange(ctx, u, target, hash, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUserByEmail(ctx, u.Email); err != nil {
		t.Fatalf("request alone must not replace the old address: %v", err)
	}
	if err := s.RequestEmailChange(ctx, u, "different@example.com", hash, time.Minute); !hasCode(err, "COOLDOWN") {
		t.Fatalf("expected account-wide cooldown, got %v", err)
	}
	if _, err := s.ConfirmEmailChange(ctx, other, target, code); !hasCode(err, "INVALID_CODE") {
		t.Fatalf("another account cannot claim the code: %v", err)
	}
	if _, err := s.ConfirmEmailChange(ctx, u, "different@example.com", code); !hasCode(err, "INVALID_CODE") {
		t.Fatalf("the code cannot confirm a different address: %v", err)
	}
	if _, err := s.ConfirmEmailChange(ctx, u, target, "000000"); !hasCode(err, "INVALID_CODE") {
		t.Fatalf("expected incorrect code error, got %v", err)
	}
	updated, err := s.ConfirmEmailChange(ctx, u, target, code)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Email != target || !updated.EmailVerified || updated.TokenVersion != u.TokenVersion+1 {
		t.Fatalf("unexpected new email, verification or session version")
	}
	if _, err := s.GetUserByEmail(ctx, u.Email); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old address must no longer resolve: %v", err)
	}
	if _, err := s.ConfirmEmailChange(ctx, u, target, code); !hasCode(err, "SESSION_REVOKED") {
		t.Fatalf("old session should be revoked, got %v", err)
	}
	if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, code, "not-used"); !hasCode(err, "INVALID_CODE") {
		t.Fatalf("old email must not be usable for password recovery: %v", err)
	}
}

func TestResetPasswordCodeFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := newUser(t, s, "reset@example.com")
	const code = "123456"
	hash := security.HashCode(code)
	if err := s.IssueCode(ctx, u.Email, u.ID, "reset_password", hash, time.Minute); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, "000000", "not-used"); !hasCode(err, "INVALID_CODE") {
			t.Fatalf("expected INVALID_CODE, got %v", err)
		}
	}
	if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, code, "not-used"); !hasCode(err, "TOO_MANY_ATTEMPTS") {
		t.Fatalf("failed attempts must persist, got %v", err)
	}
	if err := s.IssueCode(ctx, u.Email, u.ID, "reset_password", hash, -time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, code, "not-used"); !hasCode(err, "CODE_EXPIRED") {
		t.Fatalf("expected CODE_EXPIRED, got %v", err)
	}
	if err := s.IssueCode(ctx, u.Email, u.ID, "reset_password", hash, time.Minute); err != nil {
		t.Fatal(err)
	}
	const newPassword = "Changed-password-24"
	newHash, err := security.HashPassword(newPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, code, newHash); err != nil {
		t.Fatal(err)
	}
	updated, err := s.GetUserByID(ctx, u.ID)
	if err != nil || !security.CheckPassword(updated.PasswordHash, newPassword) || updated.TokenVersion != u.TokenVersion+1 {
		t.Fatalf("password and token version must be updated: %v", err)
	}
	if err := s.ResetPasswordWithCode(ctx, u.ID, u.Email, code, "not-used"); !hasCode(err, "INVALID_CODE") {
		t.Fatalf("code should be single-use, got %v", err)
	}
}
