package accounts

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, _, err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCreateAdminOnce(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	if exists, err := AdminExists(ctx, db); err != nil || exists {
		t.Fatalf("new database: admin exists %v, err %v; want false", exists, err)
	}
	if _, err := CreateAdmin(ctx, db, "admin@example.org", time.Now()); err != nil {
		t.Fatal(err)
	}
	if exists, err := AdminExists(ctx, db); err != nil || !exists {
		t.Errorf("after CreateAdmin: admin exists %v, err %v; want true", exists, err)
	}
	if _, err := CreateAdmin(ctx, db, "other@example.org", time.Now()); !errors.Is(err, ErrAdminExists) {
		t.Errorf("second admin: err %v, want ErrAdminExists", err)
	}
}

const lifetime = 30 * 24 * time.Hour

func TestSessionLifetime(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	id, err := CreateAdmin(ctx, db, "admin@example.org", t0)
	if err != nil {
		t.Fatal(err)
	}
	token, err := NewSession(ctx, db, id, t0, lifetime)
	if err != nil {
		t.Fatal(err)
	}

	check := func(name string, now time.Time, wantRenewed bool, wantErr error) {
		t.Helper()
		acc, renewed, err := SessionAccount(ctx, db, token, now, lifetime, true)
		if !errors.Is(err, wantErr) || renewed != wantRenewed {
			t.Errorf("%s: renewed %v, err %v; want %v, %v", name, renewed, err, wantRenewed, wantErr)
		}
		if err == nil && (acc.ID != id || !acc.IsAdmin()) {
			t.Errorf("%s: account %+v, want the admin", name, acc)
		}
	}
	check("just signed in", t0.Add(time.Minute), false, nil)
	check("after two hours: renewed", t0.Add(2*time.Hour), true, nil)
	// Renewed at t0+2h, so it lasts until t0+2h+30d, past the first expiry.
	check("after 30 days", t0.Add(lifetime+time.Hour), true, nil)
	check("30 days after the last use", t0.Add(2*lifetime+2*time.Hour), false, ErrNoSession)

	if _, _, err := SessionAccount(ctx, db, "unknown", t0, lifetime, true); !errors.Is(err, ErrNoSession) {
		t.Errorf("unknown token: err %v, want ErrNoSession", err)
	}

	token, err = NewSession(ctx, db, id, t0, lifetime)
	if err != nil {
		t.Fatal(err)
	}
	if err := EndSession(ctx, db, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SessionAccount(ctx, db, token, t0, lifetime, true); !errors.Is(err, ErrNoSession) {
		t.Errorf("after EndSession: err %v, want ErrNoSession", err)
	}
}

func TestValidEmail(t *testing.T) {
	tests := map[string]bool{
		"name@example.org":            true,
		"Name.Surname@example.co.uk":  true,
		"":                            false,
		"name":                        false,
		"name@":                       false,
		"@example.org":                false,
		"Name <name@example.org>":     false,
		"<name@example.org>":          false,
		"name@example.org, other@x.y": false,
		strings.Repeat("a", 64) + "@" + strings.Repeat("b", 190) + ".org": false, // 259 characters
	}
	for in, want := range tests {
		if got := ValidEmail(in); got != want {
			t.Errorf("ValidEmail(%q) = %v, want %v", in, got, want)
		}
	}
}
