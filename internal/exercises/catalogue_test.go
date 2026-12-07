package exercises

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"
)

// published returns a new exercise with the given title, description and
// number of segments, published at the given time.
func published(t *testing.T, db *sql.DB, title, description string, segments int, at time.Time) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := Create(ctx, db, 1, title, description, DefaultVoice, now)
	if err != nil {
		t.Fatal(err)
	}
	for range segments {
		if _, err := AddSegment(ctx, db, id, "A sentence.", 50, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE segments SET audio_status = ? WHERE exercise_id = ?`, Ready, id); err != nil {
		t.Fatal(err)
	}
	if err := Publish(ctx, db, id, at); err != nil {
		t.Fatal(err)
	}
	return id
}

// attempt stores an attempt of learner on the segment at pos.
func attempt(t *testing.T, db *sql.DB, learner, exercise int64, pos int, score float64) {
	t.Helper()
	s := segment(t, db, exercise, pos)
	if _, err := db.Exec(`INSERT INTO attempts (learner_id, exercise_id, segment_id, exercise_title, segment_text, score, created_at)
		VALUES (?, ?, ?, 'Title', ?, ?, 0)`, learner, exercise, s.ID, s.Text, score); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogue(t *testing.T) {
	db := newDB(t)
	ctx := context.Background()
	for _, nick := range []string{"BlueOtter", "RedFox"} {
		if _, err := db.Exec(`INSERT INTO learners (nickname, token_hash, created_at, last_active_at)
			VALUES (?, ?, 0, 0)`, nick, nick); err != nil {
			t.Fatal(err)
		}
	}
	older := published(t, db, "Older", "", 4, now)
	newer := published(t, db, "Newer", "", 2, now.Add(time.Hour))
	draft(t, db, "Not listed.")

	// Learner 1: on the older exercise, best 1 and 0.5 on two segments of
	// four; learner 2's attempt isn't theirs.
	attempt(t, db, 1, older, 1, 0.2)
	attempt(t, db, 1, older, 1, 1)
	attempt(t, db, 1, older, 2, 0.5)
	attempt(t, db, 2, newer, 1, 1)

	list, err := Catalogue(ctx, db, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{ID: newer, Title: "Newer", Segments: 2},
		{ID: older, Title: "Older", Segments: 4, Attempted: 2, Score: 0.375},
	}
	if !slices.Equal(list, want) {
		t.Errorf("Catalogue(learner 1) = %+v, want %+v", list, want)
	}

	// A republish moves the older exercise to the top (D142).
	if err := Unpublish(ctx, db, older, now); err != nil {
		t.Fatal(err)
	}
	if err := Publish(ctx, db, older, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, err = Catalogue(ctx, db, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != older || list[0].Attempted != 0 {
		t.Errorf("Catalogue(no learner) after a republish = %+v, want the older first, nothing attempted", list)
	}
}

func TestSearch(t *testing.T) {
	list := []Entry{
		{ID: 1, Title: "Perché studiare", Description: ""},
		{ID: 2, Title: "At the airport", Description: "Checking in, at the GATE"},
		{ID: 3, Title: "Café", Description: "Ordering a coffee"},
	}
	for _, tt := range []struct {
		query string
		want  []int64
	}{
		{"", []int64{1, 2, 3}},
		{"  ", []int64{1, 2, 3}},
		{"PERCHE", []int64{1}},        // case and accents ignored
		{"perché", []int64{1}},        // also in the query
		{"cafe", []int64{3}},          // accent in the title
		{"gate", []int64{2}},          // in the description
		{"port", []int64{2}},          // a substring
		{"at the", []int64{2}},        // spaces inside are kept
		{"coffee shop", []int64(nil)}, // no match
	} {
		var got []int64
		for _, e := range Search(list, tt.query) {
			got = append(got, e.ID)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Search(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}
