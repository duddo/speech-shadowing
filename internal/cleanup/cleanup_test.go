package cleanup

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// TestOnce is T21's acceptance check: with the inactivity parameter at a
// short value, the job deletes what it should and nothing else.
func TestOnce(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, _, err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, p := range settings.ParamList {
		values[p.Key] = settings.FormatNumber(p.Default)
	}
	values["learner_inactivity_months"] = "1"
	params, errs := settings.ParseParams(values)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if err := store.SaveParams(ctx, params); err != nil {
		t.Fatal(err)
	}

	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	day := 24 * time.Hour
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Learners: one inactive for 2 months, one active 10 days ago; an
	// attempt each.
	exec(`INSERT INTO learners (id, nickname, token_hash, created_at, last_active_at) VALUES
		(1, 'OldOtter', x'01', 0, ?), (2, 'NewNewt', x'02', 0, ?)`, ago(61*day), ago(10*day))
	exec(`INSERT INTO attempts (learner_id, exercise_title, segment_text, score, created_at) VALUES
		(1, 'T', 'S', 0.5, 0), (2, 'T', 'S', 0.5, 0)`)
	// An author with an expired and a live session, and expired (used or
	// not) and live links.
	exec(`INSERT INTO accounts (id, email, role, status, created_at) VALUES (1, 'a@example.org', 'admin', 'active', 0)`)
	exec(`INSERT INTO account_sessions (token_hash, account_id, created_at, expires_at) VALUES
		(x'10', 1, 0, ?), (x'11', 1, 0, ?)`, ago(time.Minute), ago(-time.Hour))
	exec(`INSERT INTO sign_in_links (token_hash, account_id, purpose, created_at, expires_at, used_at) VALUES
		(x'20', 1, 'sign_in', 0, ?, NULL), (x'21', 1, 'sign_in', 0, ?, 5), (x'22', 1, 'invitation', 0, ?, NULL)`,
		ago(time.Minute), ago(time.Minute), ago(-day))
	// A segment that refers to an old audio file.
	exec(`INSERT INTO exercises (id, author_id, title, description, voice, status, created_at, updated_at)
		VALUES (1, 1, 'T', '', 'en-GB-f', 'published', 0, 0)`)
	exec(`INSERT INTO segments (exercise_id, position, text, audio_source, audio_status, audio_file)
		VALUES (1, 1, 'S', 'tts', 'ready', 'used.mp3')`)

	// Files: old ones were last changed just over FileAge ago, new ones
	// just under.
	audioDir, tmpDir := filepath.Join(dir, "audio"), filepath.Join(dir, "tmp")
	touch := func(path string, old bool) {
		t.Helper()
		when := now.Add(-FileAge + time.Hour)
		if old {
			when = now.Add(-FileAge - time.Hour)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	file := func(path string, old bool) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		touch(path, old)
	}
	file(filepath.Join(audioDir, "used.mp3"), true)
	file(filepath.Join(audioDir, "stray.mp3"), true)
	file(filepath.Join(audioDir, "just-saved.mp3"), false)
	file(filepath.Join(audioDir, "notes.txt"), true)
	file(filepath.Join(tmpDir, "recording.webm"), true)
	file(filepath.Join(tmpDir, "job", "part.wav"), true) // a folder left by a job
	touch(filepath.Join(tmpDir, "job"), true)
	file(filepath.Join(tmpDir, "in-use.webm"), false)

	job := Job{DB: db, Settings: store, AudioDir: audioDir, TmpDir: tmpDir, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r, err := job.Once(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Report{Learners: 1, Sessions: 1, Links: 2, TmpFiles: 2, AudioFiles: 1}); r != want {
		t.Errorf("report %+v, want %+v", r, want)
	}
	for query, want := range map[string]int{
		"SELECT count(*) FROM learners WHERE id = 2":                     1,
		"SELECT count(*) FROM learners":                                  1,
		"SELECT count(*) FROM attempts WHERE learner_id = 2":             1,
		"SELECT count(*) FROM attempts":                                  1,
		"SELECT count(*) FROM account_sessions WHERE token_hash = x'11'": 1,
		"SELECT count(*) FROM account_sessions":                          1,
		"SELECT count(*) FROM sign_in_links WHERE token_hash = x'22'":    1,
		"SELECT count(*) FROM sign_in_links":                             1,
		"SELECT count(*) FROM accounts":                                  1,
		"SELECT count(*) FROM segments":                                  1,
	} {
		if got := count(t, db, query); got != want {
			t.Errorf("%s: %d, want %d", query, got, want)
		}
	}
	if got, want := names(t, audioDir), []string{"just-saved.mp3", "notes.txt", "used.mp3"}; !slices.Equal(got, want) {
		t.Errorf("audio after cleanup: %v, want %v", got, want)
	}
	if got, want := names(t, tmpDir), []string{"in-use.webm"}; !slices.Equal(got, want) {
		t.Errorf("tmp after cleanup: %v, want %v", got, want)
	}

	// A second run finds nothing more.
	if r, err := job.Once(ctx, now); err != nil || r != (Report{}) {
		t.Errorf("second run: %+v, %v; want nothing deleted", r, err)
	}
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// names returns the names in dir, sorted.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return list
}

func TestNext(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Skip(err)
	}
	at := func(month time.Month, day, hour, min int) time.Time {
		return time.Date(2026, month, day, hour, min, 0, 0, rome)
	}
	for _, tt := range []struct{ now, want time.Time }{
		{at(12, 19, 2, 59), at(12, 19, 3, 0)},
		{at(12, 19, 3, 0), at(12, 20, 3, 0)},
		{at(12, 19, 23, 30), at(12, 20, 3, 0)},
		{at(12, 31, 12, 0), time.Date(2027, 1, 1, 3, 0, 0, 0, rome)},
		{at(10, 24, 12, 0), at(10, 25, 3, 0)}, // the night clocks go back
	} {
		if got := next(tt.now); !got.Equal(tt.want) {
			t.Errorf("next(%v) = %v, want %v", tt.now, got, tt.want)
		}
	}
}
