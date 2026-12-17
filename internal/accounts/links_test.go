package accounts

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

const validity = 15 * time.Minute

// addAuthor inserts an author with the given status, as T20's invitations
// will.
func addAuthor(t *testing.T, db *sql.DB, email, status string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO accounts (email, role, status, created_at) VALUES (?, 'author', ?, 0)`, email, status)
	if err != nil {
		t.Fatal(err)
	}
}

func TestSignInLink(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	if _, err := RecoveryLink(ctx, db, t0, validity); !errors.Is(err, ErrNoAccount) {
		t.Errorf("recovery link before setup: err %v, want ErrNoAccount", err)
	}
	if _, err := CreateAdmin(ctx, db, "admin@example.org", t0); err != nil {
		t.Fatal(err)
	}
	addAuthor(t, db, "invited@example.org", "invited")
	addAuthor(t, db, "revoked@example.org", "revoked")

	for _, email := range []string{"nobody@example.org", "revoked@example.org"} {
		if _, _, err := SignInLink(ctx, db, email, t0, validity); !errors.Is(err, ErrNoAccount) {
			t.Errorf("%s: err %v, want ErrNoAccount", email, err)
		}
	}
	token, to, err := SignInLink(ctx, db, "ADMIN@example.org", t0, validity)
	if err != nil || to != "admin@example.org" {
		t.Fatalf("admin, other case: to %q, err %v; want the stored address", to, err)
	}

	// Loading the page checks the link without using it (FR-ACC-07).
	for range 2 {
		if l, err := CheckLink(ctx, db, token, t0.Add(time.Minute)); err != nil || l.Purpose != PurposeSignIn {
			t.Fatalf("check: link %+v, err %v", l, err)
		}
	}
	session, acc, purpose, err := UseLink(ctx, db, token, t0.Add(time.Minute), lifetime)
	if err != nil || !acc.IsAdmin() || purpose != PurposeSignIn {
		t.Fatalf("use: account %+v, purpose %q, err %v", acc, purpose, err)
	}
	if got, _, err := SessionAccount(ctx, db, session, t0.Add(time.Minute), lifetime, true); err != nil || got.ID != acc.ID {
		t.Errorf("the new session: account %+v, err %v", got, err)
	}
	// Once only.
	if _, _, _, err := UseLink(ctx, db, token, t0.Add(time.Minute), lifetime); !errors.Is(err, ErrInvalidLink) {
		t.Errorf("used twice: err %v, want ErrInvalidLink", err)
	}
	if _, err := CheckLink(ctx, db, token, t0.Add(time.Minute)); !errors.Is(err, ErrInvalidLink) {
		t.Errorf("check after use: err %v, want ErrInvalidLink", err)
	}

	// Within the validity only.
	token, _, _ = SignInLink(ctx, db, "admin@example.org", t0, validity)
	if _, _, _, err := UseLink(ctx, db, token, t0.Add(validity), lifetime); !errors.Is(err, ErrInvalidLink) {
		t.Errorf("expired: err %v, want ErrInvalidLink", err)
	}

	// A new link deletes the older unused one (D129).
	old, _, _ := SignInLink(ctx, db, "admin@example.org", t0, validity)
	recovery, err := RecoveryLink(ctx, db, t0, validity)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckLink(ctx, db, old, t0); !errors.Is(err, ErrInvalidLink) {
		t.Errorf("older link after a new one: err %v, want ErrInvalidLink", err)
	}
	if _, _, purpose, err := UseLink(ctx, db, recovery, t0, lifetime); err != nil || purpose != PurposeRecovery {
		t.Errorf("recovery link: purpose %q, err %v", purpose, err)
	}

	// An invited account becomes active (FR-ACC-08).
	token, _, _ = SignInLink(ctx, db, "invited@example.org", t0, validity)
	if _, _, _, err := UseLink(ctx, db, token, t0, lifetime); err != nil {
		t.Fatal(err)
	}
	var status string
	db.QueryRow("SELECT status FROM accounts WHERE email = 'invited@example.org'").Scan(&status)
	if status != "active" {
		t.Errorf("invited account after sign-in: %s, want active", status)
	}

	// A revoked account's link doesn't work (D122).
	token, _, _ = SignInLink(ctx, db, "invited@example.org", t0, validity)
	db.Exec("UPDATE accounts SET status = 'revoked' WHERE email = 'invited@example.org'")
	if _, _, _, err := UseLink(ctx, db, token, t0, lifetime); !errors.Is(err, ErrInvalidLink) {
		t.Errorf("revoked account: err %v, want ErrInvalidLink", err)
	}
}

// TestRecoveryEndsSessions checks that a recovery link ends every session of
// the admin, and a sign-in link none (D190).
func TestRecoveryEndsSessions(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	id, err := CreateAdmin(ctx, db, "admin@example.org", t0)
	if err != nil {
		t.Fatal(err)
	}
	old, err := NewSession(ctx, db, id, t0, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	works := func(session string) bool {
		_, _, err := SessionAccount(ctx, db, session, t0.Add(time.Minute), lifetime, false)
		return err == nil
	}

	token, _, _ := SignInLink(ctx, db, "admin@example.org", t0, validity)
	if _, _, _, err := UseLink(ctx, db, token, t0, lifetime); err != nil {
		t.Fatal(err)
	}
	if !works(old) {
		t.Error("a sign-in link ended another session")
	}

	token, err = RecoveryLink(ctx, db, t0, validity)
	if err != nil {
		t.Fatal(err)
	}
	session, _, _, err := UseLink(ctx, db, token, t0, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	if works(old) || !works(session) {
		t.Errorf("after recovery: old session works %v, new one %v; want false, true", works(old), works(session))
	}
}
