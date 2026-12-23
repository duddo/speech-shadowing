package server

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/audio"
	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/web"
)

// practiceExercise creates an exercise of the admin with the given
// sentences, published if publish is true. The first has TTS audio of 2 s,
// the others the author's own; their files needn't exist.
func practiceExercise(t *testing.T, db *sql.DB, publish bool, texts ...string) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := exercises.Create(ctx, db, 1, "At the airport", "", exercises.DefaultVoice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for i, text := range texts {
		if _, err := exercises.AddSegment(ctx, db, id, text, 50, time.Now()); err != nil {
			t.Fatal(err)
		}
		source := exercises.SourceTTS
		if i > 0 {
			source = exercises.SourceAuthor
		}
		if _, err := db.Exec(`UPDATE segments SET audio_status = ?, audio_source = ?, audio_file = ?, audio_ms = 2000
			WHERE exercise_id = ? AND position = ?`, exercises.Ready, source, fmt.Sprintf("seg%d.mp3", i+1), id, i+1); err != nil {
			t.Fatal(err)
		}
	}
	if publish {
		if err := exercises.Publish(ctx, db, id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// newPracticeApp returns an app with fake audio processing and a fake
// speech-to-text, which hears stt.text.
func newPracticeApp(t *testing.T) (*app, http.Handler, *fakeEngines, string) {
	t.Helper()
	a, h, admin := newAdminApp(t)
	stt := &fakeEngines{}
	a.audio, a.stt = fakeAudio{}, stt
	return a, h, stt, admin
}

// takeRequest is a take sent as practice.js sends it.
func takeRequest(path, take string, cookies ...*http.Cookie) *http.Request {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("audio", "recording")
	fw.Write([]byte(take))
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, path, &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("HX-Request", "true")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func send(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// startLearner presses Start on an exercise and returns the learner cookie.
func startLearner(t *testing.T, h http.Handler, id int64, cookies ...*http.Cookie) *http.Cookie {
	t.Helper()
	return learnerCookieOf(t, visit(h, http.MethodPost, fmt.Sprintf("/exercises/%d/start", id), cookies...))
}

func attempts(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM attempts`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPracticeView(t *testing.T) {
	a, h, _, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "Where is the gate?", "I have two bags.")
	base := fmt.Sprintf("/exercises/%d", id)

	// Without a learner: back to the exercise page, where Start is.
	if rec := visit(h, http.MethodGet, base+"/segments/1"); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != base {
		t.Errorf("no learner: status %d to %q, want 303 to the exercise page", rec.Code, rec.Header().Get("Location"))
	}
	learner := startLearner(t, h, id)

	body := visit(h, http.MethodGet, base+"/segments/1", learner).Body.String()
	for _, want := range []string{
		"Where is the gate?", "Sentence 1 / 2", `href="` + base + `/segments/2"`, `aria-disabled="true"`,
		`src="/audio/seg1.mp3"`, "Synthetic voice", `data-action="` + base + `/segments/1/attempts"`,
		`data-max="10"`, // 3 × 2 s, above the 5 s floor, rounded up to 10 s (FR-PRA-08, D199)
	} {
		if !strings.Contains(body, want) {
			t.Errorf("segment 1 lacks %q", want)
		}
	}
	body = visit(h, http.MethodGet, base+"/segments/2", learner).Body.String()
	if !strings.Contains(body, `href="`+base+`/summary"`) || strings.Contains(body, "Synthetic voice") {
		t.Errorf("segment 2, the last, recorded by the author: want Next to the summary and no synthetic voice")
	}
	for _, n := range []string{"0", "3", "x"} {
		if rec := visit(h, http.MethodGet, base+"/segments/"+n, learner); rec.Code != http.StatusNotFound {
			t.Errorf("segment %s: status %d, want 404", n, rec.Code)
		}
	}
}

// TestAttempt follows a take through its outcomes (FR-SCO-01, FR-PRA-09,
// 12, 16; D38, D73, D132). It also keeps the names of the blocks attempt
// replies with (take-result, take-short, take-nothing, take-busy) in step
// with practice.html: a name without its block fails to render.
func TestAttempt(t *testing.T) {
	a, h, stt, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "I don't like rainy days.", "See you soon.")
	path := fmt.Sprintf("/exercises/%d/segments/1/attempts", id)
	learner := startLearner(t, h, id)

	stt.text = "I don't like rain days"
	rec := send(h, takeRequest(path, "take", learner))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "<html") ||
		!strings.Contains(body, "83 %") || !strings.Contains(body, `<span class="diff-word diff-wrong">`) ||
		!strings.Contains(body, `Say “<span lang="en">rainy</span>”`) || !strings.Contains(body, fmt.Sprintf(`href="/exercises/%d/segments/2"`, id)) {
		t.Fatalf("a take: status %d, want 200 with the result fragment:\n%s", rec.Code, body)
	}
	var title, text string
	var score float64
	if err := a.db.QueryRow(`SELECT exercise_title, segment_text, score FROM attempts`).Scan(&title, &text, &score); err != nil {
		t.Fatal(err)
	}
	if title != "At the airport" || text != "I don't like rainy days." || score < 0.83 || score > 0.84 {
		t.Errorf("attempt stored as %q, %q, %v", title, text, score)
	}

	stt.text = "i do not like rainy days"
	if body := send(h, takeRequest(path, "take", learner)).Body.String(); !strings.Contains(body, "Perfect") {
		t.Errorf("a perfect take: want Perfect:\n%s", body)
	}

	for _, tt := range []struct {
		name, take, heard string
		err               error
		status            int
		want              string
	}{
		{"silent", "silence", "", nil, 422, "Too short"},
		{"too short once trimmed", "short", "", nil, 422, "Too short"},
		{"longer than the limit", "long", "", nil, 422, "Too short"}, // D132: the same message
		{"past the decoding cap", "huge", "", nil, 422, "Too short"}, // D187
		{"nothing recognised", "take", " ... ", nil, 422, "Nothing recognised"},
		{"not audio", "broken", "", nil, 500, ""},
		{"speech-to-text fails", "take", "", errors.New("no reply within 1m0s"), 500, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := attempts(t, a.db)
			stt.text, stt.err = tt.heard, tt.err
			rec := send(h, takeRequest(path, tt.take, learner))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("status %d, want %d with %q:\n%s", rec.Code, tt.status, tt.want, rec.Body)
			}
			if n := attempts(t, a.db); n != before {
				t.Errorf("%d attempts stored, want none", n-before)
			}
		})
	}
	stt.err = nil

	// Busy: no transcription slot frees up before the request gives up.
	var held []func()
	for range a.settings.Get().Params.TranscriptionsMax() {
		release, _ := a.transcriptions.acquire(context.Background(), a.settings.Get().Params.TranscriptionsMax(), time.Second)
		held = append(held, release)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if rec := send(h, takeRequest(path, "take", learner).WithContext(ctx)); rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "The server is busy") {
		t.Errorf("all slots taken: status %d, want 503 busy:\n%s", rec.Code, rec.Body)
	}
	for _, release := range held {
		release()
	}

	// Without a learner, a take is refused.
	if rec := send(h, takeRequest(path, "take")); rec.Code != http.StatusForbidden {
		t.Errorf("no learner: status %d, want 403", rec.Code)
	}
}

// panicSTT is a speech-to-text that panics.
type panicSTT struct{}

func (panicSTT) Transcribe(context.Context, []byte, string) (string, error) { panic("engine bug") }

// TestTranscriptionPanic checks that a panic while transcribing frees the
// transcription slot: else, after a few, every take would be "busy".
func TestTranscriptionPanic(t *testing.T) {
	a, h, _, _ := newPracticeApp(t)
	a.stt = panicSTT{}
	id := practiceExercise(t, a.db, true, "Hello there.")
	learner := startLearner(t, h, id)
	if rec := send(h, takeRequest(fmt.Sprintf("/exercises/%d/segments/1/attempts", id), "take", learner)); rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
	if a.transcriptions.used != 0 {
		t.Errorf("%d transcription slots still taken after a panic, want 0", a.transcriptions.used)
	}
}

// TestTakeTemplates keeps practice.js in step with practice.html: every
// state the script shows, showState("name"), needs <template
// id="take-name"> in the page.
func TestTakeTemplates(t *testing.T) {
	script, err := fs.ReadFile(web.Static, "practice.js")
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`\bshowState\("([a-z-]+)"\)`).FindAllStringSubmatch(string(script), -1)
	if len(names) < 7 { // the scan found next to nothing: it is broken
		t.Fatalf("only %d state names found in practice.js", len(names))
	}
	a, h, _, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "Hello there.")
	page := visit(h, http.MethodGet, fmt.Sprintf("/exercises/%d/segments/1", id), startLearner(t, h, id)).Body.String()
	for _, m := range names {
		if !strings.Contains(page, `<template id="take-`+m[1]+`">`) {
			t.Errorf("practice.js shows the state %q, but the page has no <template id=\"take-%s\">", m[1], m[1])
		}
	}
}

// TestPreview checks that a draft's takes are scored but not stored
// (D49, D130), and that only its author and the admin may practise it.
func TestPreview(t *testing.T) {
	a, h, stt, admin := newPracticeApp(t)
	id := practiceExercise(t, a.db, false, "Hello there.")
	session := &http.Cookie{Name: sessionCookie, Value: admin}
	learner := startLearner(t, h, id, session)
	base := fmt.Sprintf("/exercises/%d", id)

	if rec := visit(h, http.MethodGet, base+"/segments/1", learner); rec.Code != http.StatusNotFound {
		t.Errorf("a draft without the admin's session: status %d, want 404", rec.Code)
	}
	if body := visit(h, http.MethodGet, base+"/segments/1", learner, session).Body.String(); !strings.Contains(body, "Preview") {
		t.Errorf("a draft for the admin: want the Preview label")
	}
	stt.text = "hello there"
	if rec := send(h, takeRequest(base+"/segments/1/attempts", "take", learner, session)); rec.Code != http.StatusOK {
		t.Errorf("a preview take: status %d, want 200", rec.Code)
	}
	if n := attempts(t, a.db); n != 0 {
		t.Errorf("%d preview attempts stored, want none", n)
	}
	if body := visit(h, http.MethodGet, base+"/summary", learner, session).Body.String(); !strings.Contains(body, "not attempted") {
		t.Errorf("the summary of a preview: want nothing attempted:\n%s", body)
	}
}

func TestSummary(t *testing.T) {
	a, h, stt, _ := newPracticeApp(t)
	id := practiceExercise(t, a.db, true, "One two three four.", "Five six.", "Seven.")
	base := fmt.Sprintf("/exercises/%d", id)
	if rec := visit(h, http.MethodGet, base+"/summary"); rec.Code != http.StatusSeeOther {
		t.Errorf("no learner: status %d, want 303", rec.Code)
	}
	learner := startLearner(t, h, id)
	for _, heard := range []string{"one two", "one two three"} { // best: 75 %
		stt.text = heard
		send(h, takeRequest(base+"/segments/1/attempts", "take", learner))
	}
	stt.text = "five six"
	send(h, takeRequest(base+"/segments/2/attempts", "take", learner))

	body := visit(h, http.MethodGet, base+"/summary", learner).Body.String()
	// (0.75 + 1 + 0) / 3 = 58 %, rounded down.
	for _, want := range []string{"58 %", "2 / 3 attempted", "75 %", "100 %", "not attempted", `href="` + base + `/segments/1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("summary lacks %q:\n%s", want, body)
		}
	}
}

// TestRecordingsDeleted follows T17's acceptance criteria with the real
// ffmpeg: no recording is left on disk after an attempt, also on errors.
func TestRecordingsDeleted(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't installed")
	}
	a, h, stt, _ := newPracticeApp(t)
	a.audio = audio.New(a.settings, a.tmpDir)
	id := practiceExercise(t, a.db, true, "Hello there.")
	path := fmt.Sprintf("/exercises/%d/segments/1/attempts", id)
	learner := startLearner(t, h, id)

	// A WebM take as Chrome sends it: a tone standing in for speech.
	take := filepath.Join(t.TempDir(), "take.webm")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "aevalsrc='if(between(t,0.3,1.8),0.1*sin(2*PI*440*t),0)':s=48000:d=2", "-c:a", "libopus", take).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
	webm, err := os.ReadFile(take)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		take   []byte
		err    error
		status int
	}{
		{"scored", webm, nil, http.StatusOK},
		{"speech-to-text fails", webm, errors.New("down"), http.StatusInternalServerError},
		{"not audio", []byte("not audio"), nil, http.StatusInternalServerError},
	} {
		stt.text, stt.err = "hello there", tt.err
		if rec := send(h, takeRequest(path, string(tt.take), learner)); rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
		if left, _ := os.ReadDir(a.tmpDir); len(left) > 0 {
			t.Errorf("%s: %d files left in tmp", tt.name, len(left))
		}
	}
}

// TestRecordingMax checks the learner recording limit: 3× the reference,
// at least 5 s, rounded up to a multiple of 5 s (FR-PRA-08, D199).
func TestRecordingMax(t *testing.T) {
	for _, tt := range []struct{ length, want time.Duration }{
		{0, 5 * time.Second},                        // no audio yet: the floor
		{time.Second, 5 * time.Second},              // 3 s: the floor
		{2400 * time.Millisecond, 10 * time.Second}, // 7.2 s
		{5 * time.Second, 15 * time.Second},         // 15 s exactly
		{5100 * time.Millisecond, 20 * time.Second}, // 15.3 s
	} {
		got := recordingMax(exercises.Segment{Length: tt.length}, 3, 5*time.Second)
		if got != tt.want {
			t.Errorf("reference %v: limit %v, want %v", tt.length, got, tt.want)
		}
	}
}
