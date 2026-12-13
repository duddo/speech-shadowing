// Package exercises holds exercises and their segments (FR-AUT): what the
// authors write, the state rules of authoring (D18, D115), and the TTS
// queue, which is the set of segments whose audio is pending (D79).
package exercises

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Exercise statuses (D16).
const (
	Draft     = "draft"
	Published = "published"
)

// Where a segment's audio comes from, and how far it is (06.01).
const (
	SourceTTS    = "tts"
	SourceAuthor = "author"

	Pending = "pending" // TTS is queued or generating
	Ready   = "ready"
	Failed  = "failed"
)

// DefaultVoice is the voice of a new exercise: British female (FR-AUT-04).
const DefaultVoice = "en-GB-f"

var (
	ErrNotFound = errors.New("not found")
	// ErrNotDraft: only drafts can be changed (D18).
	ErrNotDraft = errors.New("the exercise isn't a draft")
	// ErrBusy: a segment's audio is generating, so it can't change, nor
	// can the exercise's voice (D115).
	ErrBusy = errors.New("audio is generating")
	// ErrTooMany: the exercise has the most segments allowed (FR-AUT-06).
	ErrTooMany = errors.New("too many segments")
	// ErrNoSegments and ErrNotReady: publishing needs at least one segment,
	// and every segment's audio ready (FR-AUT-15).
	ErrNoSegments = errors.New("no segments")
	ErrNotReady   = errors.New("audio not ready")
)

// Exercise is an exercise, with what the lists show.
type Exercise struct {
	ID          int64
	AuthorID    int64
	AuthorEmail string
	Title       string
	Description string
	Language    string // a code, e.g. "en" (D81)
	Voice       string
	Status      string
	UpdatedAt   time.Time
	Segments    int // how many it has
}

// Segment is one segment and its reference audio.
type Segment struct {
	ID         int64
	ExerciseID int64
	Position   int // 1..n
	Text       string
	Source     string // SourceTTS or SourceAuthor
	Status     string // Pending, Ready or Failed
	File       string // the MP3 under <data>/audio/, or ""
	Length     time.Duration
	Error      string // the last TTS error, when Failed
}

const exerciseColumns = `e.id, e.author_id, a.email, e.title, e.description, e.language, e.voice, e.status, e.updated_at,
	(SELECT count(*) FROM segments s WHERE s.exercise_id = e.id)`

func scanExercise(row interface{ Scan(...any) error }) (Exercise, error) {
	var e Exercise
	var updated int64
	err := row.Scan(&e.ID, &e.AuthorID, &e.AuthorEmail, &e.Title, &e.Description, &e.Language, &e.Voice, &e.Status,
		&updated, &e.Segments)
	e.UpdatedAt = time.Unix(updated, 0)
	return e, err
}

// List returns the exercises of an author, or every exercise if all is
// true (the admin, D20), the last changed first (FR-AUT-01).
func List(ctx context.Context, db *sql.DB, authorID int64, all bool) ([]Exercise, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+exerciseColumns+`
		FROM exercises e JOIN accounts a ON a.id = e.author_id
		WHERE ? OR e.author_id = ?
		ORDER BY e.updated_at DESC, e.id DESC`, all, authorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Exercise
	for rows.Next() {
		e, err := scanExercise(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// Get returns an exercise, or ErrNotFound.
func Get(ctx context.Context, db *sql.DB, id int64) (Exercise, error) {
	e, err := scanExercise(db.QueryRowContext(ctx, `SELECT `+exerciseColumns+`
		FROM exercises e JOIN accounts a ON a.id = e.author_id WHERE e.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// Create creates a draft (FR-AUT-04) and returns its id.
func Create(ctx context.Context, db *sql.DB, authorID int64, title, description, voice string, now time.Time) (int64, error) {
	res, err := db.ExecContext(ctx, `INSERT INTO exercises
		(author_id, title, description, voice, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, authorID, title, description, voice, Draft, now.Unix(), now.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Update changes a draft's title, description and voice (FR-AUT-03). A new
// voice regenerates the TTS audio of every segment without an author
// recording (FR-AUT-10); the old audio is dropped, as it no longer matches
// (D176). queued tells whether TTS was queued.
func Update(ctx context.Context, db *sql.DB, id int64, title, description, voice string, now time.Time) (queued bool, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		cur, err := draftVoice(ctx, tx, id)
		if err != nil {
			return err
		}
		if voice != cur {
			if busy, err := anyPending(ctx, tx, id); err != nil || busy {
				return orBusy(err)
			}
			res, err := tx.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_file = NULL,
				audio_ms = NULL, audio_error = NULL, audio_retries = 0
				WHERE exercise_id = ? AND audio_source = ?`, Pending, id, SourceTTS)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			queued = n > 0
		}
		_, err = tx.ExecContext(ctx, `UPDATE exercises SET title = ?, description = ?, voice = ?, updated_at = ?
			WHERE id = ?`, title, description, voice, now.Unix(), id)
		return err
	})
	return queued, err
}

// Publish publishes a draft: it needs at least one segment, and every
// segment's audio ready (FR-AUT-15).
func Publish(ctx context.Context, db *sql.DB, id int64, now time.Time) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := draftVoice(ctx, tx, id); err != nil {
			return err
		}
		var total, ready int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(audio_status = ?), 0)
			FROM segments WHERE exercise_id = ?`, Ready, id).Scan(&total, &ready); err != nil {
			return err
		}
		switch {
		case total == 0:
			return ErrNoSegments
		case ready < total:
			return ErrNotReady
		}
		_, err := tx.ExecContext(ctx, `UPDATE exercises SET status = ?, published_at = ?, updated_at = ?
			WHERE id = ?`, Published, now.Unix(), now.Unix(), id)
		return err
	})
}

// Unpublish turns a published exercise back into a draft (D16); a draft
// stays as it is. Learners' past scores stay.
func Unpublish(ctx context.Context, db *sql.DB, id int64, now time.Time) error {
	_, err := db.ExecContext(ctx, `UPDATE exercises SET status = ?, updated_at = ?
		WHERE id = ? AND status = ?`, Draft, now.Unix(), id, Published)
	return err
}

// Delete deletes a draft and its segments (FR-AUT-16, D21). Attempts lose
// their link but keep their copies (D77). The audio files are left to the
// daily cleanup (D113).
func Delete(ctx context.Context, db *sql.DB, id int64) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := draftVoice(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM exercises WHERE id = ?`, id)
		return err
	})
}

// Segments returns an exercise's segments in order.
func Segments(ctx context.Context, db *sql.DB, exerciseID int64) ([]Segment, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+segmentColumns+` FROM segments
		WHERE exercise_id = ? ORDER BY position`, exerciseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Segment
	for rows.Next() {
		s, err := scanSegment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// GetSegment returns a segment of an exercise, or ErrNotFound.
func GetSegment(ctx context.Context, db *sql.DB, exerciseID, id int64) (Segment, error) {
	s, err := scanSegment(db.QueryRowContext(ctx, `SELECT `+segmentColumns+` FROM segments
		WHERE exercise_id = ? AND id = ?`, exerciseID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

// SegmentAt returns the segment at a position of an exercise, from 1, or
// ErrNotFound (D84).
func SegmentAt(ctx context.Context, db *sql.DB, exerciseID int64, position int) (Segment, error) {
	s, err := scanSegment(db.QueryRowContext(ctx, `SELECT `+segmentColumns+` FROM segments
		WHERE exercise_id = ? AND position = ?`, exerciseID, position))
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

const segmentColumns = `id, exercise_id, position, text, audio_source, audio_status,
	coalesce(audio_file, ''), coalesce(audio_ms, 0), coalesce(audio_error, '')`

func scanSegment(row interface{ Scan(...any) error }) (Segment, error) {
	var s Segment
	var ms int64
	err := row.Scan(&s.ID, &s.ExerciseID, &s.Position, &s.Text, &s.Source, &s.Status, &s.File, &ms, &s.Error)
	s.Length = time.Duration(ms) * time.Millisecond
	return s, err
}

// AddSegment adds a segment at the end of a draft and queues its TTS
// (FR-AUT-06, 08). max is the most segments an exercise may have.
func AddSegment(ctx context.Context, db *sql.DB, exerciseID int64, text string, max int, now time.Time) (int64, error) {
	var id int64
	err := inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := draftVoice(ctx, tx, exerciseID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM segments WHERE exercise_id = ?`, exerciseID).Scan(&n); err != nil {
			return err
		}
		if n >= max {
			return ErrTooMany
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO segments (exercise_id, position, text, audio_source, audio_status)
			VALUES (?, ?, ?, ?, ?)`, exerciseID, n+1, text, SourceTTS, Pending)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return touch(ctx, tx, exerciseID, now)
	})
	return id, err
}

// UpdateText changes a segment's text. New text discards an author
// recording and the old audio, and queues TTS (FR-AUT-14, D48); the same
// text changes nothing. queued tells whether TTS was queued.
func UpdateText(ctx context.Context, db *sql.DB, exerciseID, id int64, text string, now time.Time) (queued bool, err error) {
	err = changeSegment(ctx, db, exerciseID, id, now, func(tx *sql.Tx, s Segment) error {
		if text == s.Text {
			return nil
		}
		queued = true
		_, err := tx.ExecContext(ctx, `UPDATE segments SET text = ?, audio_source = ?, audio_status = ?,
			audio_file = NULL, audio_ms = NULL, audio_error = NULL, audio_retries = 0 WHERE id = ?`,
			text, SourceTTS, Pending, id)
		return err
	})
	return queued, err
}

// SetRecording makes file, already processed, the segment's audio: the
// author's own recording (FR-AUT-11). It is allowed after a failed TTS
// (D116).
func SetRecording(ctx context.Context, db *sql.DB, exerciseID, id int64, file string, length time.Duration, now time.Time) error {
	return changeSegment(ctx, db, exerciseID, id, now, func(tx *sql.Tx, _ Segment) error {
		_, err := tx.ExecContext(ctx, `UPDATE segments SET audio_source = ?, audio_status = ?,
			audio_file = ?, audio_ms = ?, audio_error = NULL, audio_retries = 0 WHERE id = ?`,
			SourceAuthor, Ready, file, length.Milliseconds(), id)
		return err
	})
}

// UseTTS discards the author's recording and queues TTS (FR-AUT-12).
// queued is false if the segment had no recording.
func UseTTS(ctx context.Context, db *sql.DB, exerciseID, id int64, now time.Time) (queued bool, err error) {
	err = changeSegment(ctx, db, exerciseID, id, now, func(tx *sql.Tx, s Segment) error {
		if s.Source != SourceAuthor {
			return nil
		}
		queued = true
		_, err := tx.ExecContext(ctx, `UPDATE segments SET audio_source = ?, audio_status = ?,
			audio_file = NULL, audio_ms = NULL, audio_error = NULL, audio_retries = 0 WHERE id = ?`,
			SourceTTS, Pending, id)
		return err
	})
	return queued, err
}

// RetryTTS queues a failed TTS job again, with its automatic retries
// (FR-AUT-08). queued is false if the segment hadn't failed.
func RetryTTS(ctx context.Context, db *sql.DB, exerciseID, id int64, now time.Time) (queued bool, err error) {
	err = changeSegment(ctx, db, exerciseID, id, now, func(tx *sql.Tx, s Segment) error {
		if s.Status != Failed {
			return nil
		}
		queued = true
		_, err := tx.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_error = NULL,
			audio_retries = 0 WHERE id = ?`, Pending, id)
		return err
	})
	return queued, err
}

// DeleteSegment deletes a segment and closes the gap in the positions
// (FR-AUT-07). Its audio file is left to the daily cleanup (D113).
func DeleteSegment(ctx context.Context, db *sql.DB, exerciseID, id int64, now time.Time) error {
	return changeSegment(ctx, db, exerciseID, id, now, func(tx *sql.Tx, s Segment) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM segments WHERE id = ?`, id); err != nil {
			return err
		}
		return shift(ctx, tx, exerciseID, s.Position, -1)
	})
}

// MoveSegment swaps a segment with the one before it (up) or after it
// (FR-AUT-07). At either end, nothing moves. A generating segment may move:
// its position isn't its content.
func MoveSegment(ctx context.Context, db *sql.DB, exerciseID, id int64, up bool, now time.Time) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := draftVoice(ctx, tx, exerciseID); err != nil {
			return err
		}
		var pos, n int
		err := tx.QueryRowContext(ctx, `SELECT position, (SELECT count(*) FROM segments WHERE exercise_id = ?)
			FROM segments WHERE exercise_id = ? AND id = ?`, exerciseID, exerciseID, id).Scan(&pos, &n)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		other := pos + 1
		if up {
			other = pos - 1
		}
		if other < 1 || other > n {
			return nil
		}
		// Through position 0, free, as positions are unique.
		for _, step := range [][2]int{{pos, 0}, {other, pos}, {0, other}} {
			if _, err := tx.ExecContext(ctx, `UPDATE segments SET position = ? WHERE exercise_id = ? AND position = ?`,
				step[1], exerciseID, step[0]); err != nil {
				return err
			}
		}
		return touch(ctx, tx, exerciseID, now)
	})
}

// RegenerateAll queues TTS for every segment without an author recording,
// in every exercise (D64). The current audio stays until the new one is
// ready, and stays if it fails (D114, D176). It returns how many segments
// were queued.
func RegenerateAll(ctx context.Context, db *sql.DB) (int, error) {
	res, err := db.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_error = NULL,
		audio_retries = 0 WHERE audio_source = ? AND audio_status != ?`, Pending, SourceTTS, Pending)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// changeSegment runs change on a segment of a draft, in a transaction, and
// marks the exercise changed. It refuses a segment whose audio is
// generating (D115).
func changeSegment(ctx context.Context, db *sql.DB, exerciseID, id int64, now time.Time, change func(*sql.Tx, Segment) error) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := draftVoice(ctx, tx, exerciseID); err != nil {
			return err
		}
		s, err := scanSegment(tx.QueryRowContext(ctx, `SELECT `+segmentColumns+` FROM segments
			WHERE exercise_id = ? AND id = ?`, exerciseID, id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if s.Status == Pending {
			return ErrBusy
		}
		if err := change(tx, s); err != nil {
			return err
		}
		return touch(ctx, tx, exerciseID, now)
	})
}

// draftVoice returns the voice of an exercise, if it is a draft.
func draftVoice(ctx context.Context, tx *sql.Tx, id int64) (string, error) {
	var voice, status string
	err := tx.QueryRowContext(ctx, `SELECT voice, status FROM exercises WHERE id = ?`, id).Scan(&voice, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", ErrNotFound
	case err != nil:
		return "", err
	case status != Draft:
		return "", ErrNotDraft
	}
	return voice, nil
}

// anyPending reports whether a segment of the exercise is generating.
func anyPending(ctx context.Context, tx *sql.Tx, exerciseID int64) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM segments WHERE exercise_id = ? AND audio_status = ?`,
		exerciseID, Pending).Scan(&n)
	return n > 0, err
}

func orBusy(err error) error {
	if err != nil {
		return err
	}
	return ErrBusy
}

// shift moves by delta the segments after position from. Positions are
// unique, so it goes through negative values first.
func shift(ctx context.Context, tx *sql.Tx, exerciseID int64, from, delta int) error {
	if _, err := tx.ExecContext(ctx, `UPDATE segments SET position = -(position + ?)
		WHERE exercise_id = ? AND position > ?`, delta, exerciseID, from); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE segments SET position = -position WHERE exercise_id = ? AND position < 0`, exerciseID)
	return err
}

// touch records that an author changed the exercise now: "last change" in
// the list (S10).
func touch(ctx context.Context, tx *sql.Tx, id int64, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE exercises SET updated_at = ? WHERE id = ?`, now.Unix(), id)
	return err
}

// inTx runs f in a transaction, and commits if f returns no error.
func inTx(ctx context.Context, db *sql.DB, f func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
