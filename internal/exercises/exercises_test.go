package exercises

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

var now = time.Unix(1_800_000_000, 0)

// newDB returns a migrated database with an author, account 1.
func newDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, _, err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (email, role, status, created_at) VALUES ('a@example.org', 'author', 'active', 0)`); err != nil {
		t.Fatal(err)
	}
	return db
}

// draft returns a new draft with segments of the given texts.
func draft(t *testing.T, db *sql.DB, texts ...string) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := Create(ctx, db, 1, "Title", "", DefaultVoice, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range texts {
		if _, err := AddSegment(ctx, db, id, text, 50, now); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// texts returns the exercise's segment texts in order, and checks the
// positions are 1..n.
func texts(t *testing.T, db *sql.DB, id int64) []string {
	t.Helper()
	segs, err := Segments(context.Background(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for i, s := range segs {
		if s.Position != i+1 {
			t.Errorf("segment %q at position %d, want %d", s.Text, s.Position, i+1)
		}
		list = append(list, s.Text)
	}
	return list
}

func segment(t *testing.T, db *sql.DB, id int64, pos int) Segment {
	t.Helper()
	segs, err := Segments(context.Background(), db, id)
	if err != nil || len(segs) < pos {
		t.Fatalf("segment %d: %v", pos, err)
	}
	return segs[pos-1]
}

func TestSegmentOrder(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)
	id := draft(t, db, "a", "b", "c")
	if _, err := AddSegment(ctx, db, id, "d", 3, now); !errors.Is(err, ErrTooMany) {
		t.Errorf("a fourth segment of three allowed: %v, want ErrTooMany", err)
	}
	b, c := segment(t, db, id, 2), segment(t, db, id, 3)
	for _, step := range []struct {
		seg  int64
		up   bool
		want string
	}{
		{c.ID, true, "a c b"},
		{c.ID, true, "c a b"},
		{c.ID, true, "c a b"},  // the first can't go up
		{b.ID, false, "c a b"}, // the last can't go down
		{c.ID, false, "a c b"},
	} {
		if err := MoveSegment(ctx, db, id, step.seg, step.up, now); err != nil {
			t.Fatal(err)
		}
		if got := texts(t, db, id); join(got) != step.want {
			t.Errorf("after a move: %q, want %q", join(got), step.want)
		}
	}
	db.Exec(`UPDATE segments SET audio_status = 'ready'`)
	if err := DeleteSegment(ctx, db, id, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := join(texts(t, db, id)); got != "a b" {
		t.Errorf("after deleting c: %q, want \"a b\"", got)
	}
}

func join(list []string) string {
	s := ""
	for i, x := range list {
		if i > 0 {
			s += " "
		}
		s += x
	}
	return s
}

func TestStateRules(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)
	id := draft(t, db, "Hello there.")
	s := segment(t, db, id, 1)

	// Generating: the segment and the voice can't change (D115), and the
	// exercise can't be published (FR-AUT-15).
	if _, err := UpdateText(ctx, db, id, s.ID, "Hi.", now); !errors.Is(err, ErrBusy) {
		t.Errorf("new text while generating: %v, want ErrBusy", err)
	}
	if _, err := Update(ctx, db, id, "Title", "", "en-US-m", now); !errors.Is(err, ErrBusy) {
		t.Errorf("new voice while generating: %v, want ErrBusy", err)
	}
	if err := Publish(ctx, db, id, now); !errors.Is(err, ErrNotReady) {
		t.Errorf("publish while generating: %v, want ErrNotReady", err)
	}

	// An author recording; then new text discards it (D48).
	db.Exec(`UPDATE segments SET audio_status = 'failed'`)
	if err := SetRecording(ctx, db, id, s.ID, "rec.mp3", 2*time.Second, now); err != nil {
		t.Fatal(err) // allowed after a failed TTS (D116)
	}
	if s = segment(t, db, id, 1); s.Source != SourceAuthor || s.Status != Ready || s.File != "rec.mp3" {
		t.Errorf("after recording: %+v", s)
	}
	if queued, err := UpdateText(ctx, db, id, s.ID, "Hello there.", now); err != nil || queued {
		t.Errorf("the same text: queued %v, err %v; want nothing", queued, err)
	}
	if queued, err := UpdateText(ctx, db, id, s.ID, "Hi.", now); err != nil || !queued {
		t.Errorf("new text: queued %v, err %v", queued, err)
	}
	if s = segment(t, db, id, 1); s.Source != SourceTTS || s.Status != Pending || s.File != "" {
		t.Errorf("after new text: %+v, want TTS pending with no file", s)
	}

	// Published: nothing changes (D18).
	db.Exec(`UPDATE segments SET audio_status = 'ready', audio_file = 'tts.mp3'`)
	if err := Publish(ctx, db, id, now); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSegment(ctx, db, id, "More.", 50, now); !errors.Is(err, ErrNotDraft) {
		t.Errorf("add to a published exercise: %v, want ErrNotDraft", err)
	}
	if err := Delete(ctx, db, id); !errors.Is(err, ErrNotDraft) {
		t.Errorf("delete a published exercise: %v, want ErrNotDraft", err)
	}
	if err := Unpublish(ctx, db, id, now); err != nil {
		t.Fatal(err)
	}
	if err := Delete(ctx, db, id); err != nil {
		t.Errorf("delete the draft: %v", err)
	}
}

// fakeTTS speaks with the error err, after counting the call.
type fakeTTS struct {
	calls int
	err   error
}

func (f *fakeTTS) Speak(_ context.Context, _, _ string) ([]byte, error) {
	f.calls++
	return []byte("wav"), f.err
}

// fakeAudio "processes" audio into an MP3 of 2 s.
type fakeAudio struct{}

func (fakeAudio) Reference(_ context.Context, src []byte, synthetic bool, _ time.Duration) ([]byte, time.Duration, error) {
	return append([]byte("mp3:"), src...), 2 * time.Second, nil
}

func newQueue(t *testing.T, db *sql.DB, tts *fakeTTS) *Queue {
	t.Helper()
	store, err := settings.Load(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "audio"), 0o700)
	os.Mkdir(filepath.Join(dir, "tmp"), 0o700)
	return NewQueue(db, store, tts, fakeAudio{}, filepath.Join(dir, "audio"), filepath.Join(dir, "tmp"),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestQueue(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)
	tts := &fakeTTS{}
	q := newQueue(t, db, tts)
	id := draft(t, db, "One.", "Two.")

	if err := q.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	s := segment(t, db, id, 1)
	if s.Status != Ready || s.File == "" || s.Length != 2*time.Second {
		t.Fatalf("after generating: %+v", s)
	}
	if b, err := os.ReadFile(filepath.Join(q.audioDir, s.File)); err != nil || string(b) != "mp3:wav" {
		t.Errorf("the audio file: %q, %v", b, err)
	}
	first := s.File

	// A failure is retried once (D94), then the segment fails, as it has no
	// audio left after a new voice (D176).
	tts.err, tts.calls = errors.New("engine down"), 0
	if _, err := Update(ctx, db, id, "Title", "", "en-US-m", now); err != nil {
		t.Fatal(err)
	}
	if err := q.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if s = segment(t, db, id, 1); s.Status != Failed || s.Error != "engine down" || s.File != "" {
		t.Errorf("after failing: %+v", s)
	}
	if tts.calls != 4 { // two segments, each tried twice
		t.Errorf("TTS calls: %d, want 4", tts.calls)
	}

	// Regenerate all: a failure keeps the audio the segment had (D114,
	// D176).
	tts.err = nil
	if _, err := RetryTTS(ctx, db, id, s.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := q.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	s = segment(t, db, id, 1)
	if s.Status != Ready || s.File == first {
		t.Fatalf("after retrying: %+v, want ready with a new file", s)
	}
	tts.err = errors.New("engine down")
	if n, err := RegenerateAll(ctx, db); err != nil || n != 2 { // the ready one and the failed one
		t.Fatalf("regenerate all: %d queued, %v; want 2", n, err)
	}
	if err := q.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if got := segment(t, db, id, 1); got.Status != Ready || got.File != s.File {
		t.Errorf("after a failed regeneration: %+v, want the old audio %s", got, s.File)
	}
}
