package server

import (
	"encoding/base64"
	"errors"
	"html/template"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duddo/speech-shadowing/internal/engine"
)

// The engines' tests in the settings panel (S14, D96): each shows what the
// server returned and how long it took. Both use the saved settings, like
// the test email. Neither stores anything: the file, the transcript and
// the speech live only in the request and the reply.

// sampleText is the voice test's text, until the admin changes it. In
// English, the language of the exercises (D2).
const sampleText = "The quick brown fox jumps over the lazy dog."

// testLang is the language of the speech-to-text test: English, as every
// exercise in v1 (D126).
const testLang = "en"

// multipartSlack is what a multipart body may add to the file it carries:
// boundaries and part headers.
const multipartSlack = 64 << 10

// engineTest is the result of an engine's test.
type engineTest struct {
	ErrorKey string        // message key of a problem with the input
	Error    string        // why the server failed
	Took     time.Duration // how long the server took
	Audio    time.Duration // the length of the audio, sent or received
	Text     string        // the transcript
	AudioURL template.URL  // the speech, as a data: URL (D174)
}

// testSTT transcribes the WAV file of the field "audio" (D173): it shows
// the transcript, the audio's length and how long the server took. The
// file is sent as it is.
func (a *app) testSTT(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	if s.STT.Endpoint == "" { // the page offers no test then
		http.Redirect(w, r, "/admin/settings?group=stt", http.StatusSeeOther)
		return
	}
	res := &engineTest{}
	wav, err := readUpload(w, r, "audio", s.Params.UploadMax())
	if err == nil {
		res.Audio, err = engine.WAVDuration(wav)
	}
	switch {
	case errors.Is(err, errTooLarge):
		res.ErrorKey = "settings.stt_test.too_large"
	case err != nil: // no file, or not a WAV file
		res.ErrorKey = "settings.stt_test.not_wav"
	default:
		start := time.Now()
		res.Text, err = a.stt.Transcribe(r.Context(), wav, testLang)
		res.Took = time.Since(start)
		if err != nil {
			res.Error = err.Error()
		}
	}
	data := a.newSettingsData(r, "stt", formValues(s), nil)
	data.STTTest = res
	a.renderTest(w, r, res, "stt-test-result", data)
}

// testTTS speaks the text of the field "text" with the voice of the field
// "voice": it shows a player, the audio's length and how long the server
// took.
func (a *app) testTTS(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	voice := r.PostFormValue("voice")
	text := strings.TrimSpace(r.PostFormValue("text"))
	res := &engineTest{}
	switch {
	case text == "":
		res.ErrorKey = "settings.tts_test.no_text"
	case utf8.RuneCountInString(text) > s.Params.SegmentTextMax(): // as long as a segment may be
		res.ErrorKey = "settings.tts_test.too_long"
	default:
		start := time.Now()
		wav, err := a.tts.Speak(r.Context(), voice, text)
		res.Took = time.Since(start)
		if err != nil {
			res.Error = err.Error()
			break
		}
		res.Audio, _ = engine.WAVDuration(wav) // Speak returns a valid WAV file
		res.AudioURL = template.URL("data:audio/wav;base64," + base64.StdEncoding.EncodeToString(wav))
	}
	data := a.newSettingsData(r, "tts", formValues(s), nil)
	data.TestVoice, data.TestText = voice, text
	data.TTSTest = res
	a.renderTest(w, r, res, "tts-test-result", data)
}

// renderTest writes a test's result: with htmx only the result's block,
// otherwise the whole page. A problem with the input is a 400 (06.02); a
// failed test is a 200, like a failed test email.
func (a *app) renderTest(w http.ResponseWriter, r *http.Request, res *engineTest, block string, data settingsData) {
	status := http.StatusOK
	if res.ErrorKey != "" {
		status = http.StatusBadRequest
	}
	if r.Header.Get("HX-Request") == "true" {
		a.renderFragment(w, r, status, "settings", block, data)
		return
	}
	a.render(w, r, status, "settings", data)
}

var errTooLarge = errors.New("file too large")

// readUpload returns the file of a multipart form's field, at most limit
// bytes, or errTooLarge. The whole body is limited too, so a larger one
// isn't read; the form stays in memory, with no temporary file.
func readUpload(w http.ResponseWriter, r *http.Request, field string, limit int64) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit+multipartSlack)
	if err := r.ParseMultipartForm(limit + multipartSlack); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, errTooLarge
		}
		return nil, err
	}
	// The form is in memory, within the limit; if a larger limit ever
	// made it spill to disk, its files go as soon as the file is read.
	defer r.MultipartForm.RemoveAll()
	f, h, err := r.FormFile(field)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if h.Size > limit {
		return nil, errTooLarge
	}
	return io.ReadAll(f)
}
