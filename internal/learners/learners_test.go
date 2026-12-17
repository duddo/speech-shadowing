package learners

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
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

// TestWords checks the nickname words: a capital letter and then lower-case
// ASCII letters, no word twice, and every adjective + animal pair at most
// 16 characters, so a 4-digit suffix fits in 20 (D146).
func TestWords(t *testing.T) {
	word := regexp.MustCompile(`^[A-Z][a-z]+$`)
	seen := map[string]bool{}
	for _, w := range append(append([]string{}, adjectives...), animals...) {
		if !word.MatchString(w) {
			t.Errorf("%q: want a capital letter, then lower-case ASCII letters", w)
		}
		if seen[w] {
			t.Errorf("%q is listed twice", w)
		}
		seen[w] = true
	}
	for _, adj := range adjectives {
		for _, animal := range animals {
			if n := len(adj + animal); n > 16 {
				t.Errorf("%s%s: %d characters, want at most 16", adj, animal, n)
			}
		}
	}
}

func TestCreate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	newName = func() string { return "BlueOtter" }
	t.Cleanup(func() { newName = randomName })

	first, token, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Nickname != "BlueOtter" {
		t.Errorf("first nickname %q, want BlueOtter", first.Nickname)
	}

	// The same pair again, also in another case: a numeric suffix (D44).
	newName = func() string { return "blueotter" }
	second, _, err := Create(ctx, db, now)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^blueotter[1-9][0-9]{0,3}$`).MatchString(second.Nickname) {
		t.Errorf("second nickname %q, want blueotter and a suffix of 1 to 4 digits", second.Nickname)
	}

	got, _, err := ByToken(ctx, db, token, now, true)
	if err != nil || got != first {
		t.Errorf("ByToken = %+v, %v; want %+v", got, err, first)
	}
	if _, _, err := ByToken(ctx, db, "unknown", now, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("ByToken with an unknown token: %v, want ErrNotFound", err)
	}
}

// TestByTokenRenews checks that activity is recorded, and the cookie
// renewed, at most once every renewEvery (FR-LRN-04, 11).
func TestByTokenRenews(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	start := time.Unix(1_800_000_000, 0)
	l, token, err := Create(ctx, db, start)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		at      time.Time
		renewed bool
		active  time.Time // last_active_at after the call
	}{
		{start.Add(time.Minute), false, start},
		{start.Add(renewEvery), true, start.Add(renewEvery)},
		{start.Add(renewEvery + time.Minute), false, start.Add(renewEvery)},
	} {
		_, renewed, err := ByToken(ctx, db, token, tt.at, true)
		if err != nil {
			t.Fatal(err)
		}
		var active int64
		if err := db.QueryRow(`SELECT last_active_at FROM learners WHERE id = ?`, l.ID).Scan(&active); err != nil {
			t.Fatal(err)
		}
		if renewed != tt.renewed || active != tt.active.Unix() {
			t.Errorf("at +%s: renewed %v, last active +%s; want %v, +%s", tt.at.Sub(start), renewed,
				time.Unix(active, 0).Sub(start), tt.renewed, tt.active.Sub(start))
		}
	}
}
