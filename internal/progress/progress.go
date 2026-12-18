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
	rows, err := attemptRows(ctx, db, learnerID)
	if err != nil {
		return nil, err
	}
	// The rows come latest first, so exercises are created in the order of
	// their latest attempt.
	var exercises groups[exerciseGroup]
	for _, r := range rows {
		exercises.get(r.exerciseKey(), func() *exerciseGroup { return newExerciseGroup(r) }).add(r)
	}
	list := make([]ExerciseHistory, len(exercises.list))
	for i, g := range exercises.list {
		list[i] = g.history()
	}
	return list, nil
}

// attemptRow is an attempt with what still exists of its exercise and
// segment. A NULL reference is deleted content (D77): its current fields
// are then empty, and its copies are what is left.
type attemptRow struct {
	exerciseID, segmentID   sql.NullInt64
	copiedTitle, copiedText string
	score                   float64
	at                      int64

	title, language string
	published       bool
	total           int // the exercise's current segments
	text            string
	position        int
}

// attemptRows returns a learner's attempts, the latest first.
func attemptRows(ctx context.Context, db *sql.DB, learnerID int64) ([]attemptRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT a.exercise_id, a.segment_id, a.exercise_title, a.segment_text,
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
	var list []attemptRow
	for rows.Next() {
		var r attemptRow
		if err := rows.Scan(&r.exerciseID, &r.segmentID, &r.copiedTitle, &r.copiedText, &r.score, &r.at,
			&r.title, &r.language, &r.published, &r.total, &r.text, &r.position); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// groupKey names a group of attempts (D111): content that exists by its
// ID, deleted content by its copy.
type groupKey struct {
	id   int64
	copy string // when id is 0
}

func (r attemptRow) exerciseKey() groupKey {
	if r.exerciseID.Valid {
		return groupKey{id: r.exerciseID.Int64}
	}
	return groupKey{copy: r.copiedTitle}
}

func (r attemptRow) segmentKey() groupKey {
	if r.segmentID.Valid {
		return groupKey{id: r.segmentID.Int64}
	}
	return groupKey{copy: r.copiedText}
}

// groups holds groups by key, in the order they were created.
type groups[G any] struct {
	byKey map[groupKey]*G
	list  []*G
}

// get returns the group of key, created with create if it is new.
func (gs *groups[G]) get(key groupKey, create func() *G) *G {
	if g, ok := gs.byKey[key]; ok {
		return g
	}
	if gs.byKey == nil {
		gs.byKey = map[groupKey]*G{}
	}
	g := create()
	gs.byKey[key] = g
	gs.list = append(gs.list, g)
	return g
}

// exerciseGroup is an exercise of My progress being filled with its
// attempts.
type exerciseGroup struct {
	ExerciseHistory
	segments groups[segmentGroup]
}

type segmentGroup struct {
	SegmentHistory
	position int // 0 once deleted
}

// newExerciseGroup starts the group of r's exercise: its current title
// (D112), or the copy once deleted.
func newExerciseGroup(r attemptRow) *exerciseGroup {
	if !r.exerciseID.Valid {
		return &exerciseGroup{ExerciseHistory: ExerciseHistory{Title: r.copiedTitle}}
	}
	return &exerciseGroup{ExerciseHistory: ExerciseHistory{ID: r.exerciseID.Int64, Title: r.title,
		Language: r.language, Published: r.published, Total: r.total}}
}

// add adds an attempt to its segment's group.
func (g *exerciseGroup) add(r attemptRow) {
	s := g.segments.get(r.segmentKey(), func() *segmentGroup {
		if !r.segmentID.Valid {
			return &segmentGroup{SegmentHistory: SegmentHistory{Text: r.copiedText, Deleted: true}}
		}
		return &segmentGroup{SegmentHistory: SegmentHistory{Text: r.text}, position: r.position}
	})
	s.Attempts = append(s.Attempts, Attempt{At: time.Unix(r.at, 0), Score: r.score})
	s.Best = max(s.Best, r.score)
}

// history returns the exercise with its segments in order, and its score
// over the current ones (FR-CAT-04, FR-PRG-06).
func (g *exerciseGroup) history() ExerciseHistory {
	slices.SortFunc(g.segments.list, segmentOrder)
	var sum float64
	for _, s := range g.segments.list {
		g.Segments = append(g.Segments, s.SegmentHistory)
		if !s.Deleted {
			sum += s.Best
			g.Attempted++
		}
	}
	if g.Total > 0 {
		g.Score = sum / float64(g.Total)
	}
	return g.ExerciseHistory
}

// segmentOrder puts the current segments first, by position, then the
// deleted ones by their first attempt: the closest to their old order.
func segmentOrder(a, b *segmentGroup) int {
	if a.Deleted != b.Deleted {
		if a.Deleted {
			return 1
		}
		return -1
	}
	return cmp.Or(cmp.Compare(a.position, b.position), a.firstAttempt().Compare(b.firstAttempt()))
}

// firstAttempt is the time of the segment's first attempt: the last, as
// they are the latest first.
func (s *segmentGroup) firstAttempt() time.Time {
	return s.Attempts[len(s.Attempts)-1].At
}
