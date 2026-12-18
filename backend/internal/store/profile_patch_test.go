package store

import (
	"context"
	"testing"

	"github.com/phygitalcore/backend/internal/model"
)

func TestProfilePatchPreservesOmittedFields(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := newUser(t, s, "profile@example.invalid")
	phone, telegram, avatar, birth := "+123456789", "@fixture", "/uploads/old.png", "2000-02-29"
	if _, err := s.PatchProfile(ctx, u.ID, model.ProfilePatch{Phone: &phone, Telegram: &telegram, Avatar: &avatar, BirthDate: &birth}); err != nil {
		t.Fatal(err)
	}
	first, newAvatar := "Changed", "/uploads/new.png"
	errs := make(chan error, 2)
	go func() {
		_, err := s.PatchProfile(ctx, u.ID, model.ProfilePatch{FirstName: &first})
		errs <- err
	}()
	go func() {
		_, err := s.PatchProfile(ctx, u.ID, model.ProfilePatch{Avatar: &newAvatar})
		errs <- err
	}()
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	u, err := s.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.FirstName != first || u.Telegram != telegram || u.Phone != phone || u.AvatarURL != newAvatar || u.BirthDate == nil || *u.BirthDate != birth {
		t.Fatalf("updates did not preserve omitted fields: %+v", u.User)
	}
	empty := ""
	u, err = s.PatchProfile(ctx, u.ID, model.ProfilePatch{Telegram: &empty, Avatar: &empty, BirthDate: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if u.Telegram != "" || u.AvatarURL != "" || u.BirthDate != nil || u.Phone != phone {
		t.Fatalf("explicit removal did not preserve other fields: %+v", u.User)
	}
}

func TestCreateUserWithFullProfile(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	profile := model.ProfileInput{FirstName: "Анна", LastName: "Тест", Phone: "+79000000000", Telegram: "@example", BirthDate: "2002-03-04", Bio: "Игрок", Avatar: "/uploads/test.png"}
	created, err := s.CreateUserWithProfile(ctx, "profile@qa.invalid", "unused", profile, model.RoleUser, true)
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.GetUserByID(ctx, created.ID)
	if err != nil || user.Phone != profile.Phone || user.Telegram != profile.Telegram || user.BirthDate == nil || *user.BirthDate != profile.BirthDate || user.Bio != profile.Bio || user.AvatarURL != profile.Avatar {
		t.Fatal("incomplete persisted profile", err)
	}
}
