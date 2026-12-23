package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/duddo/speech-shadowing/internal/audio"
	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/learners"
	"github.com/duddo/speech-shadowing/internal/progress"
	"github.com/duddo/speech-shadowing/internal/scoring"
)

// The practice loop (FR-PRA, S3, S4): a segment's view, an attempt at it,
// and the summary. Each needs a learner (L in 06.02); on a draft, also the
// session of its author or the admin, and attempts aren't stored (preview,
// D49, D130).
//
// The recording area of the view is driven by practice.js: it records,
// sends the take, and shows the reply. The server's replies to an attempt
// are the area's states: the result (200), "too short" or "nothing
// recognised" (422), "busy" (503). Anything else is the "error" state,
// which the page holds, as it does the states the browser alone decides.

// audioProcessor is what the app does with audio: audio.FFmpeg, replaced
// in tests.
type audioProcessor interface {
	exercises.Processor
	Recording(ctx context.Context, src []byte, max time.Duration) (audio.Recording, error)
}

// practiceData is what a segment's view shows (S3).
type practiceData struct {
	Exercise exercises.Exercise
	Segment  exercises.Segment
	Preview  bool // a draft, seen by its author or the admin
	// Prev and Next are the paths of the segments around this one: Prev is
	// "" on the first, Next is the summary after the last (FR-PRA-02, 15).
	Prev, Next string
	Attempts   string // where takes go
	// The recorder's limits, in seconds (FR-PRA-08, 09), and the level in
	// dBFS below which a take is silent.
	RecordingMax, RecordingMin, Silence float64
	SlowSpeed                           float64 // FR-PRA-05
}

// resultData is the result of an attempt (S3 Result).
type resultData struct {
	Language string // the reference text's
	Shown    percent
	Perfect  bool // 100 %: "Perfect" (D37, D109)
	Words    []wordView
	Fixes    []fixCard // none in the red band: the learner tries again (D204)
	Retry    bool      // the score is in the red band
	Next     string
}

// summaryData is what the summary shows (S4).
type summaryData struct {
	Exercise  exercises.Exercise
	Preview   bool
	Segments  []bestView
	Shown     percent // the exercise score (FR-CAT-04)
	Attempted int
}

type bestView struct {
	progress.Best
	Shown percent
}

// practicePage shows the segment at position n (FR-PRA-01…05, D84).
// Without a learner it goes back to the exercise page, where Start is.
func (a *app) practicePage(w http.ResponseWriter, r *http.Request) {
	ex, s, _, ok := a.practiceSegment(w, r, true)
	if !ok {
		return
	}
	p := a.settings.Get().Params
	base := fmt.Sprintf("/exercises/%d", ex.ID)
	d := practiceData{
		Exercise:     ex,
		Segment:      s,
		Preview:      ex.Status == exercises.Draft,
		Next:         fmt.Sprintf("%s/segments/%d", base, s.Position+1),
		Attempts:     fmt.Sprintf("%s/segments/%d/attempts", base, s.Position),
		RecordingMax: recordingMax(s, p.RecordingMaxFactor(), p.RecordingMaxFloor()).Seconds(),
		RecordingMin: p.RecordingMin().Seconds(),
		Silence:      p.SilenceThreshold(),
		SlowSpeed:    p.SlowSpeed(),
	}
	if s.Position > 1 {
		d.Prev = fmt.Sprintf("%s/segments/%d", base, s.Position-1)
	}
	if s.Position == ex.Segments {
		d.Next = base + "/summary"
	}
	a.render(w, r, http.StatusOK, "practice", d)
}

// attempt scores a take (FR-SCO-01): it converts the recording, checks its
// length (FR-PRA-09, D132), transcribes it in turn with the others (D73),
// scores it, and stores the attempt, unless in preview. The recording only
// ever exists in memory and in the audio package's temporary files, which
// it deletes (FR-SCO-02). The reference text never goes to speech-to-text
// (FR-SCO-03).
func (a *app) attempt(w http.ResponseWriter, r *http.Request) {
	ex, s, learner, ok := a.practiceSegment(w, r, false)
	if !ok {
		return
	}
	p := a.settings.Get().Params
	upload, err := readUpload(w, r, "audio", p.UploadMax())
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	longest := recordingMax(s, p.RecordingMaxFactor(), p.RecordingMaxFloor()) + recordingSlack
	rec, err := a.audio.Recording(r.Context(), upload, longest)
	switch {
	case errors.Is(err, audio.ErrNoSpeech), errors.Is(err, audio.ErrTooLong): // D132, D187
		a.takeState(w, r, http.StatusUnprocessableEntity, "take-short")
		return
	case err != nil:
		a.serverError(w, r, fmt.Errorf("learner recording: %w", err))
		return
	case rec.Speech < p.RecordingMin() || rec.Length > longest:
		a.takeState(w, r, http.StatusUnprocessableEntity, "take-short") // D132: the same message
		return
	}

	release, err := a.transcriptions.acquire(r.Context(), p.TranscriptionsMax(), p.TranscriptionQueueTimeout())
	if err != nil {
		a.logger.Warn("transcription queue full", "err", err)
		a.takeState(w, r, http.StatusServiceUnavailable, "take-busy")
		return
	}
	// The slot is held only while transcribing, and freed even if
	// Transcribe panics: a slot never freed would make every take "busy".
	transcript, err := func() (string, error) {
		defer release()
		return a.stt.Transcribe(r.Context(), rec.WAV, ex.Language)
	}()
	if err != nil {
		a.serverError(w, r, fmt.Errorf("transcription: %w", err))
		return
	}
	result, err := a.scorer.Score(s.Text, transcript, ex.Language)
	switch {
	case errors.Is(err, scoring.ErrNothingRecognised):
		a.takeState(w, r, http.StatusUnprocessableEntity, "take-nothing") // no attempt (D38)
		return
	case err != nil:
		a.serverError(w, r, fmt.Errorf("scoring: %w", err))
		return
	}
	if ex.Status == exercises.Published {
		if err := progress.AddAttempt(r.Context(), a.db, learner.ID, ex, s, result.Score, time.Now()); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	next := fmt.Sprintf("/exercises/%d/segments/%d", ex.ID, s.Position+1)
	if s.Position == ex.Segments {
		next = fmt.Sprintf("/exercises/%d/summary", ex.ID)
	}
	shown := a.percent(result.Score)
	words, fixes := feedback(result.Words)
	retry := shown.Colour == "red"
	if retry {
		fixes = nil
	}
	a.renderFragment(w, r, http.StatusOK, "practice", "take-result", resultData{
		Language: ex.Language, Shown: shown, Perfect: shown.Value == 100,
		Words: words, Fixes: fixes, Retry: retry, Next: next,
	})
}

// takeState writes one state of the recording area, a block of the
// practice page.
func (a *app) takeState(w http.ResponseWriter, r *http.Request, status int, block string) {
	a.renderFragment(w, r, status, "practice", block, nil)
}

// summary shows the best score on each segment and the exercise score
// (FR-PRA-15, S4). In preview, attempts aren't stored, so they don't show
// (D130).
func (a *app) summary(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.visibleExercise(w, r)
	if !ok {
		return
	}
	l, ok := currentLearner(r)
	if !ok {
		http.Redirect(w, r, fmt.Sprintf("/exercises/%d", ex.ID), http.StatusSeeOther)
		return
	}
	list, err := progress.Summary(r.Context(), a.db, l.ID, ex.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	score, attempted := progress.ExerciseScore(list)
	d := summaryData{Exercise: ex, Preview: ex.Status == exercises.Draft, Shown: a.percent(score), Attempted: attempted}
	for _, b := range list {
		d.Segments = append(d.Segments, bestView{Best: b, Shown: a.percent(b.Score)})
	}
	a.render(w, r, http.StatusOK, "summary", d)
}

// practiceSegment returns the path's exercise and segment, and the
// learner, if the visitor may practise it. Without a learner, a page
// request goes back to the exercise page and an attempt is refused.
func (a *app) practiceSegment(w http.ResponseWriter, r *http.Request, page bool) (exercises.Exercise, exercises.Segment, learners.Learner, bool) {
	ex, ok := a.visibleExercise(w, r)
	if !ok {
		return ex, exercises.Segment{}, learners.Learner{}, false
	}
	l, ok := currentLearner(r)
	if !ok {
		if page {
			http.Redirect(w, r, fmt.Sprintf("/exercises/%d", ex.ID), http.StatusSeeOther)
		} else {
			a.renderError(w, r, http.StatusForbidden)
		}
		return ex, exercises.Segment{}, l, false
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	var s exercises.Segment
	if err == nil {
		s, err = exercises.SegmentAt(r.Context(), a.db, ex.ID, n)
	}
	switch {
	case err == nil:
		return ex, s, l, true
	case errors.Is(err, exercises.ErrNotFound) || errors.Is(err, strconv.ErrSyntax) || errors.Is(err, strconv.ErrRange):
		a.notFound(w, r)
	default:
		a.serverError(w, r, err)
	}
	return ex, s, l, false
}

// recordingStep rounds the recording limit up, so the learner sees a
// round number: 10 s, 15 s, 20 s (D199).
const recordingStep = 5 * time.Second

// recordingMax is the longest a take of a segment may be: a factor of the
// reference audio's length, but never less than the floor, rounded up to
// the next multiple of recordingStep (FR-PRA-08, D33, D133, D199). A
// segment with no audio yet, in a draft, gets the floor, rounded up.
func recordingMax(s exercises.Segment, factor float64, floor time.Duration) time.Duration {
	d := max(time.Duration(float64(s.Length)*factor), floor)
	return (d + recordingStep - 1) / recordingStep * recordingStep
}
