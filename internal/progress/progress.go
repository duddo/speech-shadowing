// Package progress holds the learners' attempts and what they add up to:
// the best score on each segment and the exercise score (FR-PRA-15,
// FR-CAT-04).
package progress

import (
	"context"
	"database/sql"
	"time"

	"github.com/duddo/speech-shadowing/internal/exercises"
)

// AddAttempt stores a learner's attempt at a segment: its score and time,
// with copies of the exercise's title and the segment's text, shown if they
// are deleted later (D21). Nothing else of the attempt is kept: no
// recording, no transcript (D3, D15).
func AddAttempt(ctx context.Context, db *sql.DB, learnerID int64, ex exercises.Exercise, s exercises.Segment, score float64, now time.Time) error {
	_, err := db.ExecContext(ctx, `INSERT INTO attempts
		(learner_id, exercise_id, segment_id, exercise_title, segment_text, score, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, learnerID, ex.ID, s.ID, ex.Title, s.Text, score, now.Unix())
	return err
}

// Best is a segment with a learner's best score on it.
type Best struct {
	Position  int
	Text      string
	Attempted bool
	Score     float64 // the best; 0 if not attempted
}

// Summary returns the segments of an exercise in order, each with the
// learner's best score (FR-PRA-15).
func Summary(ctx context.Context, db *sql.DB, learnerID, exerciseID int64) ([]Best, error) {
	rows, err := db.QueryContext(ctx, `SELECT s.position, s.text, count(a.id), coalesce(max(a.score), 0)
		FROM segments s LEFT JOIN attempts a ON a.segment_id = s.id AND a.learner_id = ?
		WHERE s.exercise_id = ?
		GROUP BY s.id ORDER BY s.position`, learnerID, exerciseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Best
	for rows.Next() {
		var b Best
		var n int
		if err := rows.Scan(&b.Position, &b.Text, &n, &b.Score); err != nil {
			return nil, err
		}
		b.Attempted = n > 0
		list = append(list, b)
	}
	return list, rows.Err()
}

// ExerciseScore is the mean of the best scores, a segment not attempted
// counting 0, and how many segments were attempted (FR-CAT-04, D40).
func ExerciseScore(list []Best) (score float64, attempted int) {
	if len(list) == 0 {
		return 0, 0
	}
	var sum float64
	for _, b := range list {
		sum += b.Score
		if b.Attempted {
			attempted++
		}
	}
	return sum / float64(len(list)), attempted
}
