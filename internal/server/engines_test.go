package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/duddo/speech-shadowing/internal/settings"
)

// fakeEngines answers for both engines, with what the test sets.
type fakeEngines struct {
	text string
	wav  []byte
	err  error
}

func (f *fakeEngines) Transcribe(_ context.Context, _ []byte, _ string) (string, error) {
	return f.text, f.err
}

func (f *fakeEngines) Speak(_ context.Context, _, _ string) ([]byte, error) {
	return f.wav, f.err
}

// testWAV returns a WAV file of 16 kHz, 16-bit mono with n bytes of audio
// (32000 bytes a second).
func testWAV(n int) []byte {
	le := binary.LittleEndian
	b := []byte("RIFF")
	b = le.AppendUint32(b, uint32(36+n))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint32(b, 16000)
	b = le.AppendUint32(b, 32000)
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(n))
	return append(b, make([]byte, n)...)
}

// post sends a POST from the site itself, as the admin, with htmx if asked.
func post(h http.Handler, path, token, contentType string, body []byte, htmx bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// uploadWAV sends file to the STT test, with htmx.
func uploadWAV(h http.Handler, token string, file []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("audio", "test.wav")
	fw.Write(file)
	mw.Close()
	return post(h, "/admin/settings/stt/test", token, mw.FormDataContentType(), body.Bytes(), true)
}

func TestSTTTest(t *testing.T) {
	a, h, admin := newAdminApp(t)
	fake := &fakeEngines{text: "Hello there."}
	a.stt = fake
	ctx := context.Background()

	if body := do(h, "GET", "/admin/settings?group=stt", admin, nil).Body.String(); !strings.Contains(body, "Save the server URL first.") ||
		strings.Contains(body, `action="/admin/settings/stt/test"`) {
		t.Error("without an STT server the page offers the test")
	}
	if rec := uploadWAV(h, admin, testWAV(32000)); rec.Code != http.StatusSeeOther {
		t.Errorf("test without an STT server: status %d, want 303", rec.Code)
	}
	if err := a.settings.SaveSTT(ctx, settings.STT{Endpoint: "http://127.0.0.1:8000"}); err != nil {
		t.Fatal(err)
	}
	if body := do(h, "GET", "/admin/settings?group=stt", admin, nil).Body.String(); !strings.Contains(body, `action="/admin/settings/stt/test"`) {
		t.Error("with an STT server the page doesn't offer the test")
	}
	if err := a.settings.SaveParams(ctx, mustParams(t, paramsForm("upload_max_mb", "1"))); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		file   []byte
		err    error
		status int
		want   string
	}{
		{"transcript", testWAV(48000), nil, http.StatusOK, "Transcribed 1.5 s of audio in 0.0 s:</p>\n  <blockquote>Hello there.</blockquote>"},
		{"server error", testWAV(32000), errors.New("server replied 500"), http.StatusOK, "The test failed after 0.0 s: server replied 500"},
		{"not WAV", []byte("ID3 an MP3 file"), nil, http.StatusBadRequest, "Choose a WAV file."},
		{"too large", testWAV(1 << 20), nil, http.StatusBadRequest, "The file is larger than 1 MB."},
		{"body too large", testWAV(2 << 20), nil, http.StatusBadRequest, "The file is larger than 1 MB."}, // not read to the end
	}
	for _, tt := range tests {
		fake.err = tt.err
		rec := uploadWAV(h, admin, tt.file)
		body := rec.Body.String()
		if rec.Code != tt.status || !strings.Contains(body, tt.want) ||
			!strings.HasPrefix(strings.TrimSpace(body), `<div id="stt-test-result">`) {
			t.Errorf("%s: status %d, body:\n%s\nwant %d with %q, only the result", tt.name, rec.Code, body, tt.status, tt.want)
		}
	}
}

func TestTTSTest(t *testing.T) {
	a, h, admin := newAdminApp(t)
	fake := &fakeEngines{wav: testWAV(64000)}
	a.tts = fake
	form := func(text string) []byte {
		return []byte(url.Values{"voice": {"en-GB-m"}, "text": {text}}.Encode())
	}
	const formType = "application/x-www-form-urlencoded"

	if body := do(h, "GET", "/admin/settings?group=tts", admin, nil).Body.String(); !strings.Contains(body, "Save the server URL of a voice first.") {
		t.Error("without a voice's server the page offers the test")
	}
	err := a.settings.SaveTTS(context.Background(), settings.TTS{"en-GB-m": {Endpoint: "http://127.0.0.1:8880"}})
	if err != nil {
		t.Fatal(err)
	}
	body := do(h, "GET", "/admin/settings?group=tts", admin, nil).Body.String()
	if !strings.Contains(body, `<option value="en-GB-m">British male</option>`) || strings.Contains(body, `value="en-GB-f"`) ||
		!strings.Contains(body, `value="The quick brown fox jumps over the lazy dog."`) {
		t.Errorf("the voice test doesn't offer exactly the voice with a server, with the sample text:\n%s", body[strings.Index(body, `<div id="tts-test">`):])
	}

	rec := post(h, "/admin/settings/tts/test", admin, formType, form("Hello."), true)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "Generated 2.0 s of audio") ||
		!strings.Contains(body, `<audio controls src="data:audio/wav;base64,UklGR`) || strings.Contains(body, "<html") {
		t.Errorf("voice test: status %d, body:\n%s", rec.Code, body)
	}
	if rec := post(h, "/admin/settings/tts/test", admin, formType, form(" "), true); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Enter a text.") {
		t.Errorf("voice test without text: status %d, body:\n%s", rec.Code, rec.Body)
	}
	if rec := post(h, "/admin/settings/tts/test", admin, formType, form(strings.Repeat("a", 201)), true); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Enter at most 200 characters.") {
		t.Errorf("voice test with a text over the limit: status %d, body:\n%s", rec.Code, rec.Body)
	}
	// Without htmx: the whole page, with what was entered and the result.
	fake.err = errors.New("no reply within 1m0s")
	rec = post(h, "/admin/settings/tts/test", admin, formType, form("Hello."), false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "<html") ||
		!strings.Contains(body, `name="text" value="Hello."`) || !strings.Contains(body, "The test failed after 0.0 s: no reply within 1m0s") {
		t.Errorf("voice test without htmx: status %d, body:\n%s", rec.Code, body)
	}
}

// mustParams parses a parameters form that the test knows is valid.
func mustParams(t *testing.T, form url.Values) settings.Params {
	t.Helper()
	values := map[string]string{}
	for k := range form {
		values[k] = form.Get(k)
	}
	p, errs := settings.ParseParams(values)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return p
}
