package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func newGrant(id string, now time.Time) *store.AccessGrant {
	return &store.AccessGrant{ID: id, UserID: "usr_1", OrganizationID: "org_1", Kind: store.GrantOAuth, ClientID: "client_1", Name: "App", Scopes: []string{"flags:read"}, CreatedAt: now}
}

func accessBundle(t *testing.T) (*store.Bundle, context.Context, time.Time) {
	t.Helper()
	b, err := Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	if err := b.Meta.CreateUser(ctx, &store.User{ID: "usr_1", Email: "a@example.com", Name: "A", PasswordHash: "x", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := b.Meta.CreateOrganization(ctx, &store.Organization{ID: "org_1", Name: "O", OwnerID: "usr_1", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	return b, ctx, now
}

// A refresh token used again long after it was spent was stolen: everything
// the connection has stops. Right after, it is the app renewing twice at once.
func TestRefreshTokenReuse(t *testing.T) {
	b, ctx, now := accessBundle(t)
	pair := func(n string) []store.AccessToken {
		return []store.AccessToken{{Hash: "a" + n, Kind: store.TokenAccess, ExpiresAt: now.Add(time.Hour)}, {Hash: "r" + n, Kind: store.TokenRefresh, ExpiresAt: now.Add(24 * time.Hour)}}
	}
	if err := b.Access.CreateGrant(ctx, newGrant("grt_1", now), pair("1")...); err != nil {
		t.Fatal(err)
	}
	later := now.Add(48 * time.Hour)
	rotate := func(at time.Duration, client, n string) error {
		_, err := b.Access.RotateRefreshToken(ctx, "r1", client, now.Add(at), 30*time.Second, later, pair(n)...)
		return err
	}
	if err := rotate(0, "client_2", "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another client used the token: %v", err)
	}
	if err := rotate(0, "client_1", "2"); err != nil {
		t.Fatal(err)
	}
	if err := rotate(5*time.Second, "client_1", "3"); err != nil {
		t.Fatalf("two renewals at once: %v", err)
	}
	if _, err := b.Access.GetGrantByToken(ctx, "a3", now, store.TokenAccess); err != nil {
		t.Fatal(err)
	}
	if err := rotate(time.Minute, "client_1", "4"); !errors.Is(err, store.ErrTokenReused) {
		t.Fatalf("a stolen token gives %v", err)
	}
	for _, token := range []string{"a1", "a2", "a3", "a4"} {
		if _, err := b.Access.GetGrantByToken(ctx, token, now.Add(time.Minute), store.TokenAccess); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s still works: %v", token, err)
		}
	}
}

func TestOAuthCodeOnlyOnce(t *testing.T) {
	b, ctx, now := accessBundle(t)
	if err := b.Access.SaveOAuthCode(ctx, &store.OAuthCode{Hash: "c1", ClientID: "client_1", Grant: *newGrant("", now), ExpiresAt: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	token := store.AccessToken{Hash: "a1", Kind: store.TokenAccess, ExpiresAt: now.Add(time.Hour)}
	if err := b.Access.SpendOAuthCode(ctx, "c1", now, newGrant("grt_1", now), token); err != nil {
		t.Fatal(err)
	}
	if err := b.Access.SpendOAuthCode(ctx, "c1", now, newGrant("grt_2", now)); !errors.Is(err, store.ErrTokenReused) {
		t.Fatalf("a used code gives %v", err)
	}
	if _, err := b.Access.GetGrantByToken(ctx, "a1", now, store.TokenAccess); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the first connection still works: %v", err)
	}
}

func TestAccessExpiryAndCleanup(t *testing.T) {
	b, ctx, now := accessBundle(t)
	g := newGrant("grt_1", now)
	at := now.Add(time.Hour)
	g.Kind, g.ClientID, g.ExpiresAt = store.GrantPersonal, "", &at
	if err := b.Access.CreateGrant(ctx, g, store.AccessToken{Hash: "p1", Kind: store.TokenPersonal}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Access.GetGrantByToken(ctx, "p1", now, store.TokenAccess); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a token passes for another kind: %v", err)
	}
	if _, err := b.Access.GetGrantByToken(ctx, "p1", at.Add(time.Second), store.TokenPersonal); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an expired token works: %v", err)
	}
	for i, when := range []time.Time{now.AddDate(0, 0, -100), now} {
		if err := b.Access.RecordAgentActivity(ctx, &store.AgentActivity{ID: []string{"aga_1", "aga_2"}[i], OrganizationID: "org_1", GrantID: "grt_1", UserID: "usr_1", Tool: "list_flags", Access: "read", Status: "ok", CreatedAt: when}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Access.PruneAccess(ctx, now, now.AddDate(0, 0, -90)); err != nil {
		t.Fatal(err)
	}
	list, err := b.Access.ListAgentActivity(ctx, store.ActivityQuery{OrganizationID: "org_1"})
	if err != nil || len(list) != 1 || list[0].ID != "aga_2" {
		t.Fatalf("activity after cleanup: %v %v", list, err)
	}
	if _, err := b.Access.GetGrantByToken(ctx, "p1", now, store.TokenPersonal); err != nil {
		t.Fatalf("cleanup took a live token: %v", err)
	}
}
