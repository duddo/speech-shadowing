// Package cleanup runs the daily cleanup (05, Key flows): it deletes
// inactive learners (FR-LRN-11), expired sign-in links and sessions, stray
// temporary files, and reference audio that no segment refers to (D113).
package cleanup

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/settings"
)

// Hour is the hour of the day, server time, at which the job runs: at
// night, when nobody practises (D202).
const Hour = 3

// FileAge is how old a file must be to count as stray (D202). A file in
// use is far younger: a recording being scored, a TTS job, an audio file
// just saved and about to be referred to all last minutes at most, with
// every timeout at its maximum.
const FileAge = 24 * time.Hour

// Job is the cleanup job.
type Job struct {
	DB       *sql.DB
	Settings *settings.Store
	AudioDir string // reference audio (06.01)
	TmpDir   string // temporary files (D3)
	Logger   *slog.Logger
}

// Run runs the job every night at Hour, until ctx ends (06.04, D89).
func (j *Job) Run(ctx context.Context) {
	for {
		now := time.Now()
		timer := time.NewTimer(next(now).Sub(now))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if _, err := j.Once(ctx, time.Now()); err != nil && ctx.Err() == nil {
			j.Logger.Error("cleanup", "err", err)
		}
	}
}

// next returns the first time at Hour after now, in now's location.
func next(now time.Time) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), Hour, 0, 0, 0, now.Location())
	if !t.After(now) {
		t = time.Date(now.Year(), now.Month(), now.Day()+1, Hour, 0, 0, 0, now.Location())
	}
	return t
}

// Report says how much a run deleted.
type Report struct {
	Learners, Sessions, Links, TmpFiles, AudioFiles int
}

// Once runs the job once, as at now, and logs what it deleted: counts
// only, no personal data (D93). Each step runs even if an earlier one
// failed; the error is the first failure.
func (j *Job) Once(ctx context.Context, now time.Time) (Report, error) {
	var r Report
	months := j.Settings.Get().Params.LearnerInactivityMonths()
	errs := []error{
		j.deleteRows(ctx, &r.Learners,
			// As "forget me" (FR-LRN-10): the attempts go with the learner,
			// by the foreign key.
			"DELETE FROM learners WHERE last_active_at < ?", now.AddDate(0, -months, 0).Unix()),
		j.deleteRows(ctx, &r.Sessions, "DELETE FROM account_sessions WHERE expires_at <= ?", now.Unix()),
		j.deleteRows(ctx, &r.Links, "DELETE FROM sign_in_links WHERE expires_at <= ?", now.Unix()),
		j.deleteTmp(&r.TmpFiles, now),
		j.deleteAudio(ctx, &r.AudioFiles, now),
	}
	j.Logger.Info("cleanup done", "learners", r.Learners, "sessions", r.Sessions, "links", r.Links,
		"tmp_files", r.TmpFiles, "audio_files", r.AudioFiles)
	return r, errors.Join(errs...)
}

// deleteRows runs a DELETE and adds the rows it deleted to n.
func (j *Job) deleteRows(ctx context.Context, n *int, query string, args ...any) error {
	res, err := j.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	deleted, err := res.RowsAffected()
	*n += int(deleted)
	return err
}

// deleteTmp deletes what in the tmp folder is older than FileAge: left
// behind by a request or a job that ended badly. Folders go whole.
func (j *Job) deleteTmp(n *int, now time.Time) error {
	return j.deleteOld(j.TmpDir, n, now, func(fs.DirEntry) bool { return true })
}

// deleteAudio deletes the reference audio files that no segment refers to
// and are older than FileAge (D113): a file is saved a moment before its
// segment refers to it.
func (j *Job) deleteAudio(ctx context.Context, n *int, now time.Time) error {
	rows, err := j.DB.QueryContext(ctx, "SELECT audio_file FROM segments WHERE audio_file IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return err
		}
		used[file] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return j.deleteOld(j.AudioDir, n, now, func(e fs.DirEntry) bool {
		return !e.IsDir() && strings.HasSuffix(e.Name(), ".mp3") && !used[e.Name()]
	})
}

// deleteOld deletes the entries of dir that match and were last changed
// more than FileAge before now, and adds how many to n.
func (j *Job) deleteOld(dir string, n *int, now time.Time, match func(fs.DirEntry) bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !match(e) {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) { // deleted meanwhile
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if now.Sub(info.ModTime()) <= FileAge {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		*n++
	}
	return errors.Join(errs...)
}
