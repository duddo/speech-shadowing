package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/audio"
	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// fakeAudio "processes" audio: "silence" has no speech, "long" lasts 40 s
// once trimmed, "huge" goes past the decoding cap, anything else lasts 2 s.
// The cap must be the one of D187.
type fakeAudio struct{}

func (fakeAudio) Reference(_ context.Context, src []byte, synthetic bool, longest time.Duration) ([]byte, time.Duration, error) {
	if want := map[bool]time.Duration{false: 31 * time.Second, true: exercises.SyntheticMax}[synthetic]; longest != want {
		return nil, 0, fmt.Errorf("cap %v, want %v", longest, want)
	}
	switch string(src) {
	case "silence":
		return nil, 0, audio.ErrNoSpeech
	case "huge":
		return nil, 0, audio.ErrTooLong
	case "long":
		return []byte("mp3"), 40 * time.Second, nil
	}
	return []byte("mp3"), 2 * time.Second, nil
}

// Recording "converts" a learner take: "silence" has no speech, "short"
// 0.2 s of it, "long" lasts 40 s, "huge" goes past the decoding cap,
// "broken" isn't audio; anything else lasts 2 s, 1.5 s of it speech. The
// cap must be the one of a segment of 2 s: 3 times its length, rounded
// up to 10 s (D199), plus 1 s (D187).
func (fakeAudio) Recording(_ context.Context, src []byte, longest time.Duration) (audio.Recording, error) {
	if longest != 11*time.Second {
		return audio.Recording{}, fmt.Errorf("cap %v, want 11s", longest)
	}
	switch string(src) {
	case "silence":
		return audio.Recording{}, audio.ErrNoSpeech
	case "huge":
		return audio.Recording{}, audio.ErrTooLong
	case "short":
		return audio.Recording{WAV: []byte("wav"), Length: time.Second, Speech: 200 * time.Millisecond}, nil
	case "long":
		return audio.Recording{WAV: []byte("wav"), Length: 40 * time.Second, Speech: 39 * time.Second}, nil
	case "broken":
		return audio.Recording{}, errors.New("ffmpeg: invalid data")
	}
	return audio.Recording{WAV: []byte("wav"), Length: 2 * time.Second, Speech: 1500 * time.Millisecond}, nil
}

// newAuthorApp returns an app with fake engines and audio processing, its
// handler and the admin's session token.
func newAuthorApp(t *testing.T) (*app, http.Handler, string) {
	t.Helper()
	a, h, token := newAdminApp(t)
	a.audio = fakeAudio{}
	a.queue.TTS = &fakeEngines{wav: testWAV(100)}
	a.queue.Audio = fakeAudio{}
	return a, h, token
}

// htmx sends a form as htmx does.
func htmx(h http.Handler, method, path, token string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("HX-Request", "true")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// record uploads an author recording, as the recorder does.
func record(h http.Handler, path, token, take string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("audio", "recording")
	fw.Write([]byte(take))
	mw.Close()
	return post(h, path, token, mw.FormDataContentType(), body.Bytes(), true)
}

var audioSrc = regexp.MustCompile(`src="/audio/([0-9a-f]{32}\.mp3)"`)

// TestAuthoring follows T14's acceptance criteria: the admin creates,
// publishes and unpublishes an exercise with TTS and own-recorded
// segments.
func TestAuthoring(t *testing.T) {
	ctx := context.Background()
	a, h, admin := newAuthorApp(t)
	must := func(rec *httptest.ResponseRecorder, status int, want string) string {
		t.Helper()
		body := rec.Body.String()
		if rec.Code != status || !strings.Contains(body, want) {
			t.Fatalf("status %d, want %d with %q:\n%s", rec.Code, status, want, body)
		}
		return body
	}

	must(do(h, "GET", "/author", admin, nil), 200, "No exercises yet.")
	must(do(h, "POST", "/author/exercises", admin, url.Values{"title": {""}}), 400, "Enter a title.")
	rec := do(h, "POST", "/author/exercises", admin, url.Values{"title": {"At the river"}, "voice": {"en-GB-m"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/author/exercises/1" {
		t.Fatalf("create: status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	ex := "/author/exercises/1"

	// The voice has no server: the page says so once, at the top (D182).
	must(do(h, "GET", ex, admin, nil), 200, "No server is set up for the voice “British male”")
	if err := a.settings.SaveTTS(ctx, settings.TTS{"en-GB-m": {Endpoint: "http://127.0.0.1:8880"}}); err != nil {
		t.Fatal(err)
	}
	if body := do(h, "GET", ex, admin, nil).Body.String(); strings.Contains(body, "No server is set up") {
		t.Error("the notice shows though the voice has a server")
	}

	// Two segments: TTS is queued, and the segment polls its status (D85).
	must(htmx(h, "POST", ex+"/segments", admin, url.Values{"text": {"…!"}}), 400, "The text has no words.")
	must(htmx(h, "POST", ex+"/segments", admin, url.Values{"text": {"Every morning, Anna walks her dog."}}),
		200, `hx-trigger="every 2s"`)
	must(htmx(h, "POST", ex+"/segments", admin, url.Values{"text": {"It was raining."}}), 200, "Generating the audio")
	must(htmx(h, "POST", ex+"/segments/1", admin, url.Values{"text": {"Changed."}}), 409, "is being generated")
	must(do(h, "POST", ex+"/publish", admin, nil), 400, "must be ready before publishing")

	if err := a.queue.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	body := must(htmx(h, "GET", ex+"/segments/1/status", admin, nil), 200, "<audio")
	if strings.Contains(body, "hx-trigger") {
		t.Error("a ready segment still polls")
	}
	file := audioSrc.FindStringSubmatch(body)
	if file == nil {
		t.Fatalf("no audio file in:\n%s", body)
	}
	rec = do(h, "GET", "/audio/"+file[1], "", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "audio/mpeg" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("GET the audio: status %d, headers %v", rec.Code, rec.Header())
	}

	// The author's own recording of segment 2 (FR-AUT-11, D177).
	must(record(h, ex+"/segments/2/recording", admin, "silence"), 422, "No speech in the recording")
	must(record(h, ex+"/segments/2/recording", admin, "long"), 422, "longer than 30 seconds")
	must(record(h, ex+"/segments/2/recording", admin, "huge"), 422, "longer than 30 seconds") // D187
	must(record(h, ex+"/segments/2/recording", admin, "take"), 200, "Your recording")

	// Publish, then nothing changes until it is unpublished (D18).
	rec = do(h, "POST", ex+"/publish", admin, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("publish: status %d:\n%s", rec.Code, rec.Body)
	}
	must(do(h, "GET", ex, admin, nil), 200, "Unpublish to edit")
	must(do(h, "GET", "/author", admin, nil), 200, "Published")
	must(htmx(h, "POST", ex+"/segments", admin, url.Values{"text": {"More."}}), 403, "")
	if rec = do(h, "POST", ex+"/unpublish", admin, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("unpublish: status %d", rec.Code)
	}
	must(do(h, "GET", ex, admin, nil), 200, "Publish")

	// Another author doesn't see it (D20). A deleted segment stops polling.
	res, err := a.db.Exec(`INSERT INTO accounts (email, role, status, created_at) VALUES ('b@example.org', 'author', 'active', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := res.LastInsertId()
	token, err := accounts.NewSession(ctx, a.db, other, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	must(do(h, "GET", ex, token, nil), 404, "")
	must(do(h, "GET", "/author", token, nil), 200, "No exercises yet.")
	must(htmx(h, "POST", ex+"/segments/1/delete", admin, nil), 200, `id="segments"`)
	if rec = htmx(h, "GET", ex+"/segments/1/status", admin, nil); rec.Code != 286 {
		t.Errorf("status of a deleted segment: %d, want 286", rec.Code)
	}
}

// TestTTSErrorDetail checks that only the admin sees why TTS failed: the
// error names the engine's address (D190).
func TestTTSErrorDetail(t *testing.T) {
	ctx := context.Background()
	a, h, admin := newAuthorApp(t)
	res, err := a.db.Exec(`INSERT INTO accounts (email, role, status, created_at) VALUES ('author@example.org', 'author', 'active', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	authorID, _ := res.LastInsertId()
	author, err := accounts.NewSession(ctx, a.db, authorID, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	id, err := exercises.Create(ctx, a.db, authorID, "Mine", "", exercises.DefaultVoice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exercises.AddSegment(ctx, a.db, id, "Hello there.", 50, time.Now()); err != nil {
		t.Fatal(err)
	}
	const detail = "server replied 500: engine at 10.0.0.5:8880 failed"
	if _, err := a.db.Exec(`UPDATE segments SET audio_status = ?, audio_error = ? WHERE exercise_id = ?`,
		exercises.Failed, detail, id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/author/exercises/%d", id)
	for _, c := range []struct {
		who, token string
		shown      bool
	}{{"author", author, false}, {"admin", admin, true}} {
		rec := do(h, "GET", path, c.token, nil)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, "role=\"alert\"") {
			t.Fatalf("%s: status %d, no failed segment:\n%s", c.who, rec.Code, body)
		}
		if got := strings.Contains(body, "10.0.0.5"); got != c.shown {
			t.Errorf("%s: detail shown %v, want %v", c.who, got, c.shown)
		}
	}
}
