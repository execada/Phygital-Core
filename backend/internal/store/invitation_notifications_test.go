package store

import (
	"context"
	"fmt"
	"testing"

	"github.com/phygitalcore/backend/internal/model"
)

func TestInviteSearchAndNotificationViews(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "captain@example.com")
	player := newUser(t, s, "player@example.com")
	phone := "+7 (912) 345-67-89"
	first, last := "Иван", "Шавров"
	if _, err := s.PatchProfile(ctx, player.ID, model.ProfilePatch{FirstName: &first, LastName: &last, Phone: &phone}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"  ШАВРОВ   Иван ", "PLAYER@EXAMPLE.COM", "(912) 345"} {
		items, _, err := s.SearchUsersForInvite(ctx, q, captain.ID, 1)
		if err != nil || len(items) != 1 || items[0].ID != player.ID {
			t.Fatalf("search %q: %v, %v", q, items, err)
		}
	}
	for _, q := range []string{"%%", "player@", "(91)", "unknown912345"} {
		items, _, err := s.SearchUsersForInvite(ctx, q, captain.ID, 1)
		if err != nil || len(items) != 0 {
			t.Fatalf("search %q unexpectedly matched: %v, %v", q, items, err)
		}
	}
	team, err := s.CreateTeam(ctx, "Alpha", "Киберспорт", captain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, team.ID+100, captain.ID, player.ID); !hasCode(err, "TEAM_NOT_FOUND") {
		t.Fatalf("expected TEAM_NOT_FOUND, got %v", err)
	}
	if _, err := s.CreateInvitation(ctx, team.ID, captain.ID, player.ID+100); !hasCode(err, "RECIPIENT_NOT_FOUND") {
		t.Fatalf("expected RECIPIENT_NOT_FOUND, got %v", err)
	}
	inv, err := s.CreateInvitation(ctx, team.ID, captain.ID, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Notify(ctx, player.ID, "system", "System", "Message", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Notify(ctx, player.ID, "team_invitation", "Stale", "Message", nil, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := s.UnreadCount(ctx, player.ID); err != nil || n != 2 {
		t.Fatalf("want 2 unread entries, got %d, %v", n, err)
	}
	if n, err := s.MarkAllNotificationsRead(ctx, player.ID); err != nil || n != 2 {
		t.Fatalf("want 2 marked entries, got %d, %v", n, err)
	}
	if n, err := s.UnreadCount(ctx, player.ID); err != nil || n != 0 {
		t.Fatalf("want 0 unread entries, got %d, %v", n, err)
	}
	active, err := s.ListNotifications(ctx, player.ID, NotificationsActive, 1, 20)
	if err != nil || len(active.Items) != 1 || active.Items[0].InvitationID == nil || *active.Items[0].InvitationID != inv.ID || !active.Items[0].Read {
		t.Fatalf("only the pending invitation should remain: %v, %v", active, err)
	}
	if err := s.RespondInvitation(ctx, inv.ID, player.ID, true); err != nil {
		t.Fatal(err)
	}
	active, err = s.ListNotifications(ctx, player.ID, NotificationsActive, 1, 20)
	if err != nil || len(active.Items) != 0 {
		t.Fatalf("no active entries expected after acceptance: %v, %v", active, err)
	}
	history, err := s.ListNotifications(ctx, player.ID, NotificationsHistory, 1, 20)
	if err != nil || len(history.Items) != 3 {
		t.Fatalf("notification history must be preserved: %v, %v", history, err)
	}
	unread, err := s.ListNotifications(ctx, captain.ID, NotificationsUnread, 1, 20)
	if err != nil || len(unread.Items) != 1 || unread.Items[0].Type != "invitation_result" {
		t.Fatalf("captain should receive one result: %v, %v", unread, err)
	}
}

func TestInviteCatalogPages(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	captain := newUser(t, s, "catalog-captain@example.com")
	for i := 0; i < 21; i++ {
		newUser(t, s, fmt.Sprintf("catalog-player-%02d@example.com", i))
	}
	first, more, err := s.SearchUsersForInvite(ctx, "", captain.ID, 1)
	if err != nil || !more || len(first) != 20 {
		t.Fatalf("first catalog page: %d items, hasMore=%t, %v", len(first), more, err)
	}
	second, more, err := s.SearchUsersForInvite(ctx, "", captain.ID, 2)
	if err != nil || more || len(second) != 1 {
		t.Fatalf("second catalog page: %d items, hasMore=%t, %v", len(second), more, err)
	}
	for _, player := range first {
		if player.ID == captain.ID || player.ID == second[0].ID {
			t.Fatalf("unexpected player on first page: %v", player.ID)
		}
	}
	if second[0].ID == captain.ID {
		t.Fatal("captain included in catalog")
	}
}
