package progress

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
)

// TestHistory checks My progress (FR-PRG-01…06): the order, the current
// title and text of what still exists (D112), the labels' data, and how
// deleted content is grouped by its copies (D77, D111).
func TestHistory(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, _, err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id, email, role, status, created_at) VALUES (1, 'a@example.org', 'admin', 'active', 0)`)
	exec(`INSERT INTO learners (id, nickname, token_hash, created_at, last_active_at) VALUES (1, 'Me', x'01', 0, 0), (2, 'Other', x'02', 0, 0)`)
	exercise := func(id int64, title, status string, texts ...string) {
		exec(`INSERT INTO exercises (id, author_id, title, voice, status, created_at, updated_at) VALUES (?, 1, ?, 'en-GB-f', ?, 0, 0)`,
			id, title, status)
		for i, text := range texts {
			exec(`INSERT INTO segments (id, exercise_id, position, text, audio_source, audio_status) VALUES (?, ?, ?, ?, 'tts', 'ready')`,
				id*10+int64(i+1), id, i+1, text)
		}
	}
	// An attempt of learner 1, or of another learner with learner 2.
	attempt := func(learner, exID, segID int64, title, text string, score float64, at int64) {
		exec(`INSERT INTO attempts (learner_id, exercise_id, segment_id, exercise_title, segment_text, score, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, learner, exID, segID, title, text, score, at)
	}

	// Exercise 1, published, 4 segments: 11 and 12 attempted, 13 deleted
	// later, 14 never attempted. Its title and segment 11 changed since.
	exercise(1, "Airport", "published", "Check-in, please.", "Window seat.", "Gate 4.", "Boarding.")
	attempt(1, 1, 11, "At the airport", "Check in please.", 0.4, 100)
	attempt(1, 1, 11, "At the airport", "Check in please.", 0.8, 200)
	attempt(1, 1, 12, "Airport", "Window seat.", 0.6, 300)
	attempt(1, 1, 13, "Airport", "Gate 4.", 0.9, 150)
	attempt(1, 1, 13, "Airport", "Gate 4.", 0.2, 160)
	exec(`DELETE FROM segments WHERE id = 13`)
	// Exercise 2, unpublished since: currently unavailable.
	exercise(2, "Hotel", "draft", "A room, please.")
	attempt(1, 2, 21, "Hotel", "A room, please.", 1, 400)
	// Exercises 3 and 4, both titled "Shop", deleted: one group, its
	// segments grouped by text.
	exercise(3, "Shop", "published", "How much?", "Thanks.")
	exercise(4, "Shop", "published", "How much?")
	attempt(1, 3, 31, "Shop", "How much?", 0.5, 50)
	attempt(1, 3, 32, "Shop", "Thanks.", 0.3, 60)
	attempt(1, 4, 41, "Shop", "How much?", 0.7, 500)
	exec(`DELETE FROM exercises WHERE id IN (3, 4)`)
	// Another learner's attempt doesn't show.
	attempt(2, 1, 12, "Airport", "Window seat.", 1, 999)

	got, err := History(ctx, db, 1)
	if err != nil {
		t.Fatal(err)
	}
	at := func(sec int64, score float64) Attempt { return Attempt{At: time.Unix(sec, 0), Score: score} }
	best11, best12 := 0.8, 0.6 // variables: summed at run time, as History does
	want := []ExerciseHistory{
		{
			Title: "Shop", // latest attempt at 500
			Segments: []SegmentHistory{
				{Text: "How much?", Deleted: true, Best: 0.7, Attempts: []Attempt{at(500, 0.7), at(50, 0.5)}},
				{Text: "Thanks.", Deleted: true, Best: 0.3, Attempts: []Attempt{at(60, 0.3)}},
			},
		},
		{
			ID: 2, Title: "Hotel", Language: "en", Published: false,
			Segments: []SegmentHistory{{Text: "A room, please.", Best: 1, Attempts: []Attempt{at(400, 1)}}},
			Score:    1, Attempted: 1, Total: 1,
		},
		{
			ID: 1, Title: "Airport", Language: "en", Published: true,
			Segments: []SegmentHistory{
				{Text: "Check-in, please.", Best: 0.8, Attempts: []Attempt{at(200, 0.8), at(100, 0.4)}},
				{Text: "Window seat.", Best: 0.6, Attempts: []Attempt{at(300, 0.6)}},
				{Text: "Gate 4.", Deleted: true, Best: 0.9, Attempts: []Attempt{at(160, 0.2), at(150, 0.9)}},
			},
			// Over the 3 current segments; the deleted one doesn't count.
			Score: (best11 + best12) / 3, Attempted: 2, Total: 3,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("History:\n got %+v\nwant %+v", got, want)
	}
	if !got[0].Deleted() || got[1].Deleted() {
		t.Errorf("Deleted: got %v, %v; want true, false", got[0].Deleted(), got[1].Deleted())
	}

	if none, err := History(ctx, db, 3); err != nil || len(none) != 0 {
		t.Errorf("History of a learner with no attempts = %v, %v; want none", none, err)
	}
}
