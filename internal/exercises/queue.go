package exercises

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/duddo/speech-shadowing/internal/engine"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// Processor turns audio into reference audio: audio.FFmpeg. It refuses
// src longer than about max (D187).
type Processor interface {
	Reference(ctx context.Context, src []byte, synthetic bool, max time.Duration) ([]byte, time.Duration, error)
}

// SyntheticMax is the longest TTS output processed: a bound for safety
// only, far above any segment's speech (D187). Longer output fails the job.
const SyntheticMax = 5 * time.Minute

// Queue generates the TTS audio of pending segments (FR-AUT-08). There is
// no jobs table: the queue is the set of segments whose audio is pending,
// so it survives a restart (D79). Up to "Concurrent TTS jobs" run at once
// (D117); a failed job is retried "TTS automatic retries" times, then the
// segment fails (D94), unless it still has audio to keep (D114, D176).
type Queue struct {
	// The engines, exported so that tests can replace them.
	TTS   engine.TTS
	Audio Processor

	db       *sql.DB
	settings *settings.Store
	audioDir string
	tmpDir   string
	logger   *slog.Logger

	wake chan struct{}
	mu   sync.Mutex
	busy map[int64]bool // the segments being generated
	jobs sync.WaitGroup
}

// NewQueue returns the queue. Audio files go in audioDir, written first in
// tmpDir.
func NewQueue(db *sql.DB, store *settings.Store, tts engine.TTS, audio Processor, audioDir, tmpDir string, logger *slog.Logger) *Queue {
	return &Queue{TTS: tts, Audio: audio, db: db, settings: store, audioDir: audioDir, tmpDir: tmpDir,
		logger: logger, wake: make(chan struct{}, 1), busy: map[int64]bool{}}
}

// Wake tells the queue that segments may be pending. It doesn't wait.
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Run generates audio until ctx ends, then waits for the jobs running. A
// job cut short leaves its segment pending, for the next start.
func (q *Queue) Run(ctx context.Context) {
	// A safety net: every change that queues TTS wakes the queue.
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		q.startJobs(ctx)
		select {
		case <-ctx.Done():
			q.jobs.Wait()
			return
		case <-q.wake:
		case <-tick.C:
		}
	}
}

// startJobs starts a job for each pending segment, up to the most jobs at
// once.
func (q *Queue) startJobs(ctx context.Context) {
	for {
		q.mu.Lock()
		if len(q.busy) >= q.settings.Get().Params.TTSJobsMax() {
			q.mu.Unlock()
			return
		}
		j, err := q.claim(ctx)
		q.mu.Unlock()
		if err != nil {
			if ctx.Err() == nil {
				q.logger.Error("tts queue", "err", err)
			}
			return
		}
		if j == nil {
			return
		}
		q.jobs.Add(1)
		go func() {
			defer q.jobs.Done()
			q.generate(ctx, *j)
			q.release(j.segment)
			q.Wake() // a slot is free
		}()
	}
}

// Drain generates the audio of every pending segment, one at a time, and
// returns when none is left. Tests use it instead of Run.
func (q *Queue) Drain(ctx context.Context) error {
	for {
		q.mu.Lock()
		j, err := q.claim(ctx)
		q.mu.Unlock()
		if err != nil || j == nil {
			return err
		}
		q.generate(ctx, *j)
		q.release(j.segment)
	}
}

// job is what generating a segment's audio needs. The text is also how
// the result is matched to the segment: text that changed meanwhile
// throws the result away.
type job struct {
	segment int64
	text    string
	voice   string
}

// claim returns the first pending segment not being generated, marked as
// being generated, or nil. The caller holds q.mu.
func (q *Queue) claim(ctx context.Context) (*job, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT s.id, s.text, e.voice FROM segments s
		JOIN exercises e ON e.id = s.exercise_id
		WHERE s.audio_status = ? ORDER BY s.id`, Pending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.segment, &j.text, &j.voice); err != nil {
			return nil, err
		}
		if !q.busy[j.segment] {
			q.busy[j.segment] = true
			return &j, nil
		}
	}
	return nil, rows.Err()
}

func (q *Queue) release(segment int64) {
	q.mu.Lock()
	delete(q.busy, segment)
	q.mu.Unlock()
}

// generate speaks a segment's text, processes it into reference audio
// with the "AI-generated" tag (FR-AUT-13, D154), stores it and makes it
// the segment's audio.
func (q *Queue) generate(ctx context.Context, j job) {
	wav, err := q.TTS.Speak(ctx, j.voice, j.text)
	var mp3 []byte
	var length time.Duration
	if err == nil {
		mp3, length, err = q.Audio.Reference(ctx, wav, true, SyntheticMax)
	}
	var file string
	if err == nil {
		file, err = SaveAudio(q.audioDir, q.tmpDir, mp3)
	}
	if ctx.Err() != nil { // shutting down: the segment stays pending
		q.removeAudio(file)
		return
	}
	if err != nil {
		q.fail(ctx, j, err)
		return
	}
	res, err := q.db.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_file = ?, audio_ms = ?,
		audio_error = NULL, audio_retries = 0
		WHERE id = ? AND audio_status = ? AND audio_source = ? AND text = ?`,
		Ready, file, length.Milliseconds(), j.segment, Pending, SourceTTS, j.text)
	if err != nil {
		q.logger.Error("tts job: save the result", "segment", j.segment, "err", err)
		q.removeAudio(file)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 { // deleted or changed meanwhile
		q.removeAudio(file)
	}
}

// fail records a failed job: the segment stays pending for a retry, or
// keeps the audio it had (D114, D176), or fails with the error, which
// the admin sees (D190).
func (q *Queue) fail(ctx context.Context, j job, cause error) {
	retries := q.settings.Get().Params.TTSRetries()
	err := inTx(ctx, q.db, func(tx *sql.Tx) error {
		var done int
		var file, text, status string
		err := tx.QueryRowContext(ctx, `SELECT audio_retries, coalesce(audio_file, ''), text, audio_status
			FROM segments WHERE id = ?`, j.segment).Scan(&done, &file, &text, &status)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (status != Pending || text != j.text)) {
			return nil // deleted or changed meanwhile
		}
		if err != nil {
			return err
		}
		switch {
		case done < retries:
			q.logger.Warn("tts job failed, will retry", "segment", j.segment, "err", cause)
			_, err = tx.ExecContext(ctx, `UPDATE segments SET audio_retries = audio_retries + 1 WHERE id = ?`, j.segment)
		case file != "":
			q.logger.Warn("tts job failed, the segment keeps its audio", "segment", j.segment, "err", cause)
			_, err = tx.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_retries = 0 WHERE id = ?`, Ready, j.segment)
		default:
			q.logger.Warn("tts job failed", "segment", j.segment, "err", cause)
			_, err = tx.ExecContext(ctx, `UPDATE segments SET audio_status = ?, audio_error = ?, audio_retries = 0
				WHERE id = ?`, Failed, cause.Error(), j.segment)
		}
		return err
	})
	if err != nil {
		q.logger.Error("tts job: record the failure", "segment", j.segment, "err", err)
	}
}

func (q *Queue) removeAudio(file string) {
	if file != "" {
		os.Remove(filepath.Join(q.audioDir, file))
	}
}

// SaveAudio stores an MP3 in dir under a new random name, so that browsers
// never play a stale cached file (06.01), and returns the name. It writes
// in tmpDir first, so a file in dir is always whole.
func SaveAudio(dir, tmpDir string, mp3 []byte) (string, error) {
	b := make([]byte, 16)
	rand.Read(b)
	name := hex.EncodeToString(b) + ".mp3"
	f, err := os.CreateTemp(tmpDir, "audio-*.mp3")
	if err != nil {
		return "", err
	}
	_, err = f.Write(mp3)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return name, nil
}
