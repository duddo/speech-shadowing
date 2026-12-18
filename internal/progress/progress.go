// Package progress holds the learners' attempts and what they add up to:
// the best score on each segment and the exercise score (FR-PRA-15,
// FR-CAT-04).
package progress

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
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

// ExerciseHistory is one exercise in My progress (FR-PRG): one that still
// exists, under its current title (D112), or the deleted ones with the
// same copied title, as one (FR-PRG-06, D111).
type ExerciseHistory struct {
	ID        int64 // 0 once deleted
	Title     string
	Language  string // of its texts; "" once deleted: attempts don't copy it
	Published bool   // it can be opened (FR-PRG-04); false once deleted
	// Segments are the segments attempted: the current ones in order, then
	// the deleted ones, in the order they were first attempted (FR-PRG-06).
	Segments []SegmentHistory
	// Score is the exercise score: the best scores on the current
	// segments, Total of them, of which Attempted attempted, over Total
	// (FR-CAT-04). Deleted segments don't count. A deleted exercise has
	// none: all three are 0.
	Score            float64
	Attempted, Total int
}

// Deleted reports whether the exercise no longer exists (FR-PRG-06).
func (e ExerciseHistory) Deleted() bool { return e.ID == 0 }

// SegmentHistory is one segment in My progress: one that still exists,
// with its current text (D112), or the deleted ones of the exercise with
// the same copied text, as one (D111).
type SegmentHistory struct {
	Text     string
	Deleted  bool
	Best     float64
	Attempts []Attempt // the latest first (FR-PRG-03)
}

// Attempt is one attempt as My progress lists it: its time and score, no
// transcript (FR-PRG-03, D15).
type Attempt struct {
	At    time.Time
	Score float64
}

// History returns a learner's progress (FR-PRG-01…06): every exercise they
// attempted, the most recently practised first.
func History(ctx context.Context, db *sql.DB, learnerID int64) ([]ExerciseHistory, error) {
	// Each attempt with what still exists of its exercise and segment: a
	// NULL reference is deleted content (D77). The latest come first, so
	// exercises appear in the order of their latest attempt.
	rows, err := db.QueryContext(ctx, `SELECT a.exercise_id, a.exercise_title, a.segment_id, a.segment_text,
			a.score, a.created_at,
			coalesce(e.title, ''), coalesce(e.language, ''), coalesce(e.status = 'published', 0),
			(SELECT count(*) FROM segments n WHERE n.exercise_id = a.exercise_id),
			coalesce(s.text, ''), coalesce(s.position, 0)
		FROM attempts a
		LEFT JOIN exercises e ON e.id = a.exercise_id
		LEFT JOIN segments s ON s.id = a.segment_id
		WHERE a.learner_id = ?
		ORDER BY a.created_at DESC, a.id DESC`, learnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// The groups (D111): an exercise by its ID, or by the copied title once
	// deleted; a segment, within its exercise, by its ID, or by the copied
	// text once deleted.
	type groupKey struct {
		id   int64
		copy string // when id is 0
	}
	type segGroup struct {
		SegmentHistory
		position int   // 0 once deleted
		first    int64 // the first attempt, to order deleted segments
	}
	type exGroup struct {
		ExerciseHistory
		segs  []*segGroup
		byKey map[groupKey]*segGroup
	}
	var groups []*exGroup
	byKey := map[groupKey]*exGroup{}
	for rows.Next() {
		var (
			exID, segID             sql.NullInt64
			copiedTitle, copiedText string
			score                   float64
			at                      int64
			title, language, text   string
			published               bool
			total, position         int
		)
		if err := rows.Scan(&exID, &copiedTitle, &segID, &copiedText, &score, &at,
			&title, &language, &published, &total, &text, &position); err != nil {
			return nil, err
		}

		exKey := groupKey{exID.Int64, ""}
		if !exID.Valid {
			exKey.copy = copiedTitle
		}
		ex := byKey[exKey]
		if ex == nil {
			ex = &exGroup{byKey: map[groupKey]*segGroup{}}
			ex.Title = copiedTitle
			if exID.Valid {
				ex.ID, ex.Title, ex.Language, ex.Published, ex.Total = exID.Int64, title, language, published, total
			}
			byKey[exKey] = ex
			groups = append(groups, ex)
		}

		segKey := groupKey{segID.Int64, ""}
		if !segID.Valid {
			segKey.copy = copiedText
		}
		seg := ex.byKey[segKey]
		if seg == nil {
			seg = &segGroup{SegmentHistory: SegmentHistory{Text: copiedText, Deleted: true}}
			if segID.Valid {
				seg.Text, seg.Deleted, seg.position = text, false, position
			}
			ex.byKey[segKey] = seg
			ex.segs = append(ex.segs, seg)
		}
		seg.Attempts = append(seg.Attempts, Attempt{At: time.Unix(at, 0), Score: score})
		seg.Best = max(seg.Best, score)
		seg.first = at // latest first: the last one seen is the first attempt
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	list := make([]ExerciseHistory, 0, len(groups))
	for _, ex := range groups {
		// Current segments by position, then deleted ones by first attempt.
		slices.SortStableFunc(ex.segs, func(a, b *segGroup) int {
			if a.Deleted != b.Deleted {
				if a.Deleted {
					return 1
				}
				return -1
			}
			if !a.Deleted {
				return cmp.Compare(a.position, b.position)
			}
			return cmp.Compare(a.first, b.first)
		})
		var sum float64
		for _, s := range ex.segs {
			ex.Segments = append(ex.Segments, s.SegmentHistory)
			if !s.Deleted {
				sum += s.Best
				ex.Attempted++
			}
		}
		if ex.Total > 0 {
			ex.Score = sum / float64(ex.Total)
		}
		list = append(list, ex.ExerciseHistory)
	}
	return list, nil
}
