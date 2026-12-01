package security

import (
	"testing"
	"time"

	"github.com/phygitalcore/backend/internal/model"
)

func TestTokenRoundTrip(t *testing.T) {
	tk := NewTokens("0123456789abcdef0123456789abcdef", time.Hour)
	token, exp, err := tk.Issue(42, model.RoleAdmin, 3)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Before(time.Now()) {
		t.Fatal("expired token issued")
	}
	c, err := tk.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if c.Sub != 42 || c.Role != "ADMIN" || c.Ver != 3 {
		t.Fatalf("unexpected claims: %+v", c)
	}
}

func TestTokenRejectsTampering(t *testing.T) {
	tk := NewTokens("0123456789abcdef0123456789abcdef", time.Hour)
	token, _, _ := tk.Issue(1, model.RoleUser, 0)
	bad := token[:len(token)-2] + "aa"
	if _, err := tk.Parse(bad); err == nil {
		t.Fatal("tampered token accepted")
	}
}

func TestExpiredToken(t *testing.T) {
	tk := NewTokens("0123456789abcdef0123456789abcdef", -time.Minute)
	token, _, _ := tk.Issue(1, model.RoleUser, 0)
	if _, err := tk.Parse(token); err != ErrExpiredToken {
		t.Fatalf("expected expired, got %v", err)
	}
}

func TestPassword(t *testing.T) {
	hash, err := HashPassword("Secret123")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "Secret123") {
		t.Fatal("valid password rejected")
	}
	if CheckPassword(hash, "Secret124") {
		t.Fatal("invalid password accepted")
	}
}

func TestCodes(t *testing.T) {
	code := GenerateCode()
	if len(code) != 6 {
		t.Fatalf("unexpected code %q", code)
	}
	h := HashCode(code)
	if !CheckCode(h, code) || CheckCode(h, "000000") {
		t.Fatal("code check failed")
	}
}
