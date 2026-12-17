package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/duddo/speech-shadowing/internal/audio"
	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// Authoring (FR-AUT, S10–S12). Every handler acts on an exercise of the
// signed-in account, or on any exercise for the admin (D20); another
// author's exercise is "not found". Only drafts change (D18), and a
// segment whose audio is generating doesn't (D115, 409).
//
// Header actions are plain forms that redirect. Segment actions use htmx:
// they return the segment, or the list when positions change; without
// htmx they redirect to the page.

// recordingSlack is how much longer than the limit an author recording may
// be after processing (D177), as for learners (D132).
const recordingSlack = time.Second

// exerciseForm is the form of an exercise's fields (FR-AUT-03): new, or in
// the editor.
type exerciseForm struct {
	Title, Description, Voice string
	Errors                    map[string]settings.FieldError
	Voices                    []string
	TitleMax, DescriptionMax  int
}

// editorData is what the exercise page shows: the editor of a draft (S11)
// or the view of a published exercise (S12).
type editorData struct {
	Exercise     exercises.Exercise
	Draft        bool
	Form         exerciseForm
	Saved        bool   // ?saved=1, after saving the fields
	PublishError string // message key: why publishing was refused
	Segments     []segmentView
	Add          addForm
	RecordingMax int // seconds, for the recorder (FR-AUT-11)
	// VoiceMissing: a draft whose voice has no server, so no audio can be
	// generated. The page says it once, at the top (D182).
	VoiceMissing bool
}

// addForm is the "Add segment" form (FR-AUT-06).
type addForm struct {
	Base     string // the exercise's path
	Text     string
	ErrorKey string
	Max      int // segments per exercise
	TextMax  int
	Full     bool // the exercise has Max segments
}

// segmentView is one segment as the editor shows it.
type segmentView struct {
	exercises.Segment
	Base         string // the segment's path
	Draft        bool
	First, Last  bool
	Poll         int // seconds between status requests while pending (D85)
	TextMax      int
	RecordingMax int
	// After a refused request: the text form open with what was typed,
	// and the message key of the problem.
	Editing  bool
	EditText string
	ErrorKey string
}

// myExercises lists the account's exercises, or all for the admin (S10).
func (a *app) myExercises(w http.ResponseWriter, r *http.Request) {
	acc, _ := signedIn(r)
	list, err := exercises.List(r.Context(), a.db, acc.ID, acc.IsAdmin())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "author", list)
}

// newExercise shows the new exercise form (FR-AUT-04, D120).
func (a *app) newExercise(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "exercise-new", a.exerciseForm("", "", exercises.DefaultVoice, nil))
}

// createExercise creates a draft and opens its editor (FR-AUT-04).
func (a *app) createExercise(w http.ResponseWriter, r *http.Request) {
	title, description, voice, errs := a.checkExerciseForm(r)
	if len(errs) > 0 {
		a.render(w, r, http.StatusBadRequest, "exercise-new", a.exerciseForm(title, description, voice, errs))
		return
	}
	acc, _ := signedIn(r)
	id, err := exercises.Create(r.Context(), a.db, acc.ID, title, description, voice, time.Now())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, exercisePath(id), http.StatusSeeOther)
}

// exercisePage shows the editor of a draft, or the view of a published
// exercise.
func (a *app) exercisePage(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	a.renderEditor(w, r, http.StatusOK, ex, func(d *editorData) {
		d.Saved = r.URL.Query().Get("saved") == "1"
	})
}

// updateExercise saves a draft's title, description and voice. A new voice
// regenerates the TTS audio (FR-AUT-10); it is refused while audio is
// generating (D115).
func (a *app) updateExercise(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	title, description, voice, errs := a.checkExerciseForm(r)
	status := http.StatusBadRequest
	if len(errs) == 0 {
		queued, err := exercises.Update(r.Context(), a.db, ex.ID, title, description, voice, time.Now())
		switch {
		case errors.Is(err, exercises.ErrBusy):
			errs = map[string]settings.FieldError{"voice": {Field: "voice", Key: "author.error.voice_busy"}}
			status = http.StatusConflict
		case err != nil:
			a.authorError(w, r, err)
			return
		default:
			if queued {
				a.queue.Wake()
			}
			http.Redirect(w, r, exercisePath(ex.ID)+"?saved=1", http.StatusSeeOther)
			return
		}
	}
	a.renderEditor(w, r, status, ex, func(d *editorData) {
		d.Form = a.exerciseForm(title, description, voice, errs)
	})
}

// publish publishes a draft, if it has segments and all their audio is
// ready (FR-AUT-15).
func (a *app) publish(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	err := exercises.Publish(r.Context(), a.db, ex.ID, time.Now())
	key := map[error]string{
		exercises.ErrNoSegments: "author.publish.no_segments",
		exercises.ErrNotReady:   "author.publish.not_ready",
	}[err]
	switch {
	case key != "":
		a.renderEditor(w, r, http.StatusBadRequest, ex, func(d *editorData) { d.PublishError = key })
	case err != nil && !errors.Is(err, exercises.ErrNotDraft): // already published: nothing to do
		a.authorError(w, r, err)
	default:
		a.logger.Info("exercise published", "exercise", ex.ID)
		http.Redirect(w, r, exercisePath(ex.ID), http.StatusSeeOther)
	}
}

// unpublish turns a published exercise back into a draft (FR-AUT-05). The
// page asks first (FR-AUT-16).
func (a *app) unpublish(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	if err := exercises.Unpublish(r.Context(), a.db, ex.ID, time.Now()); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.logger.Info("exercise unpublished", "exercise", ex.ID)
	http.Redirect(w, r, exercisePath(ex.ID), http.StatusSeeOther)
}

// deleteExercise deletes a draft (FR-AUT-16). The page asks first.
func (a *app) deleteExercise(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	if err := exercises.Delete(r.Context(), a.db, ex.ID); err != nil {
		a.authorError(w, r, err)
		return
	}
	a.logger.Info("exercise deleted", "exercise", ex.ID)
	http.Redirect(w, r, "/author", http.StatusSeeOther)
}

// addSegment adds a segment at the end and queues its TTS (FR-AUT-06, 08).
// With htmx it returns the list and a fresh form.
func (a *app) addSegment(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	p := a.settings.Get().Params
	text, key := checkText(r.PostFormValue("text"), p.SegmentTextMax())
	var id int64
	if key == "" {
		var err error
		id, err = exercises.AddSegment(r.Context(), a.db, ex.ID, text, p.SegmentsMax(), time.Now())
		switch {
		case errors.Is(err, exercises.ErrTooMany):
			key = "author.error.too_many"
		case err != nil:
			a.authorError(w, r, err)
			return
		default:
			a.queue.Wake()
		}
	}
	if key == "" && !isHTMX(r) {
		http.Redirect(w, r, fmt.Sprintf("%s#seg-%d", exercisePath(ex.ID), id), http.StatusSeeOther)
		return
	}
	status := http.StatusOK
	if key != "" {
		status = http.StatusBadRequest
	}
	a.renderEditorPart(w, r, status, ex, "segments-fragment", func(d *editorData) {
		if key != "" {
			d.Add.Text, d.Add.ErrorKey = text, key
		}
	})
}

// updateSegment changes a segment's text, which queues TTS again and
// discards an author recording (FR-AUT-07, 14).
func (a *app) updateSegment(w http.ResponseWriter, r *http.Request) {
	a.changeSegment(w, r, func(ex exercises.Exercise, s exercises.Segment) (bool, string, error) {
		text, key := checkText(r.PostFormValue("text"), a.settings.Get().Params.SegmentTextMax())
		if key != "" {
			return false, key, nil
		}
		queued, err := exercises.UpdateText(r.Context(), a.db, ex.ID, s.ID, text, time.Now())
		return queued, "", err
	})
}

// useTTS discards the author's recording and queues TTS (FR-AUT-12).
func (a *app) useTTS(w http.ResponseWriter, r *http.Request) {
	a.changeSegment(w, r, func(ex exercises.Exercise, s exercises.Segment) (bool, string, error) {
		queued, err := exercises.UseTTS(r.Context(), a.db, ex.ID, s.ID, time.Now())
		return queued, "", err
	})
}

// retryTTS queues a failed segment's TTS again (FR-AUT-08).
func (a *app) retryTTS(w http.ResponseWriter, r *http.Request) {
	a.changeSegment(w, r, func(ex exercises.Exercise, s exercises.Segment) (bool, string, error) {
		queued, err := exercises.RetryTTS(r.Context(), a.db, ex.ID, s.ID, time.Now())
		return queued, "", err
	})
}

// uploadRecording makes the author's recording the segment's audio, once
// processed (FR-AUT-11, 13). The recorder sends it with the HX-Request
// header and puts the reply in place of the segment.
func (a *app) uploadRecording(w http.ResponseWriter, r *http.Request) {
	p := a.settings.Get().Params
	a.changeSegment(w, r, func(ex exercises.Exercise, s exercises.Segment) (bool, string, error) {
		if s.Status == exercises.Pending { // don't process what would be refused
			return false, "", exercises.ErrBusy
		}
		upload, err := readUpload(w, r, "audio", p.UploadMax())
		switch {
		case errors.Is(err, errTooLarge):
			return false, "author.recording.too_large", nil
		case err != nil:
			return false, "author.recording.unusable", nil
		}
		mp3, length, err := a.audio.Reference(r.Context(), upload, false, p.AuthorRecordingMax()+recordingSlack)
		switch {
		case errors.Is(err, audio.ErrNoSpeech):
			return false, "author.recording.no_speech", nil
		case errors.Is(err, audio.ErrTooLong): // D187
			return false, "author.recording.too_long", nil
		case err != nil:
			a.logger.Warn("author recording not usable", "err", err)
			return false, "author.recording.unusable", nil
		case length > p.AuthorRecordingMax()+recordingSlack:
			return false, "author.recording.too_long", nil
		}
		file, err := exercises.SaveAudio(a.audioDir, a.tmpDir, mp3)
		if err != nil {
			return false, "", err
		}
		err = exercises.SetRecording(r.Context(), a.db, ex.ID, s.ID, file, length, time.Now())
		if err != nil {
			os.Remove(filepath.Join(a.audioDir, file))
		}
		return false, "", err
	})
}

// changeSegment runs change on the path's segment and answers: the
// segment as it is now, or a redirect without htmx. change returns whether
// TTS was queued, and the message key of a problem with the input (400,
// or 422 for a recording).
func (a *app) changeSegment(w http.ResponseWriter, r *http.Request, change func(exercises.Exercise, exercises.Segment) (bool, string, error)) {
	ex, s, ok := a.ownSegment(w, r)
	if !ok {
		return
	}
	queued, key, err := change(ex, s)
	status := http.StatusOK
	switch {
	case errors.Is(err, exercises.ErrBusy):
		status, key = http.StatusConflict, "author.error.busy"
	case err != nil:
		a.authorError(w, r, err)
		return
	case key != "" && strings.HasPrefix(key, "author.recording."):
		status = http.StatusUnprocessableEntity
	case key != "":
		status = http.StatusBadRequest
	}
	if queued {
		a.queue.Wake()
	}
	if status == http.StatusOK && !isHTMX(r) {
		http.Redirect(w, r, fmt.Sprintf("%s#seg-%d", exercisePath(ex.ID), s.ID), http.StatusSeeOther)
		return
	}
	a.renderSegment(w, r, status, ex, s.ID, func(v *segmentView) {
		v.ErrorKey = key
		if status == http.StatusBadRequest { // the text form, open again
			v.Editing, v.EditText = true, r.PostFormValue("text")
		}
	})
}

// moveSegment moves a segment up or down (FR-AUT-07).
func (a *app) moveSegment(w http.ResponseWriter, r *http.Request) {
	ex, s, ok := a.ownSegment(w, r)
	if !ok {
		return
	}
	if err := exercises.MoveSegment(r.Context(), a.db, ex.ID, s.ID, r.PostFormValue("dir") == "up", time.Now()); err != nil {
		a.authorError(w, r, err)
		return
	}
	a.segmentsReply(w, r, ex, s.ID)
}

// deleteSegment deletes a segment (FR-AUT-07).
func (a *app) deleteSegment(w http.ResponseWriter, r *http.Request) {
	ex, s, ok := a.ownSegment(w, r)
	if !ok {
		return
	}
	err := exercises.DeleteSegment(r.Context(), a.db, ex.ID, s.ID, time.Now())
	if errors.Is(err, exercises.ErrBusy) {
		a.renderSegment(w, r, http.StatusConflict, ex, s.ID, func(v *segmentView) { v.ErrorKey = "author.error.busy" })
		return
	}
	if err != nil {
		a.authorError(w, r, err)
		return
	}
	a.segmentsReply(w, r, ex, 0)
}

// segmentsReply answers a change of positions: the list with htmx, else a
// redirect to the page, at segment sid if not 0.
func (a *app) segmentsReply(w http.ResponseWriter, r *http.Request, ex exercises.Exercise, sid int64) {
	if isHTMX(r) {
		a.renderEditorPart(w, r, http.StatusOK, ex, "segments-fragment", nil)
		return
	}
	target := exercisePath(ex.ID)
	if sid != 0 {
		target += fmt.Sprintf("#seg-%d", sid)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// segmentStatus returns a segment, for the editor's polling while its
// audio is pending (D85). A segment that is gone answers 286, which stops
// htmx polling, with nothing in its place.
func (a *app) segmentStatus(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return
	}
	sid, _ := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if !isHTMX(r) {
		http.Redirect(w, r, fmt.Sprintf("%s#seg-%d", exercisePath(ex.ID), sid), http.StatusSeeOther)
		return
	}
	if _, err := exercises.GetSegment(r.Context(), a.db, ex.ID, sid); errors.Is(err, exercises.ErrNotFound) {
		w.WriteHeader(286)
		return
	}
	a.renderSegment(w, r, http.StatusOK, ex, sid, nil)
}

// regenerateAll queues TTS for every segment without an author recording
// (D64, D114). It redirects to the voices, with how many were queued.
func (a *app) regenerateAll(w http.ResponseWriter, r *http.Request) {
	n, err := exercises.RegenerateAll(r.Context(), a.db)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.queue.Wake()
	a.logger.Info("regenerate all tts", "segments", n)
	http.Redirect(w, r, fmt.Sprintf("/admin/settings?group=tts&regenerated=%d", n), http.StatusSeeOther)
}

// audioName is the form of a reference audio file's name (SaveAudio).
var audioName = regexp.MustCompile(`^[0-9a-f]{32}\.mp3$`)

// audioFile serves reference audio. A file's name changes whenever its
// audio does, so browsers may keep it forever (06.02).
func (a *app) audioFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !audioName.MatchString(name) {
		a.notFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(a.audioDir, name))
	if err != nil {
		a.notFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// ownExercise returns the path's exercise if the signed-in account may act
// on it (D20). Otherwise it answers 404 and returns false.
func (a *app) ownExercise(w http.ResponseWriter, r *http.Request) (exercises.Exercise, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return exercises.Exercise{}, false
	}
	ex, err := exercises.Get(r.Context(), a.db, id)
	acc, _ := signedIn(r)
	switch {
	case errors.Is(err, exercises.ErrNotFound) || (err == nil && ex.AuthorID != acc.ID && !acc.IsAdmin()):
		a.notFound(w, r)
		return ex, false
	case err != nil:
		a.serverError(w, r, err)
		return ex, false
	}
	return ex, true
}

// ownSegment returns the path's exercise and segment, as ownExercise does.
func (a *app) ownSegment(w http.ResponseWriter, r *http.Request) (exercises.Exercise, exercises.Segment, bool) {
	ex, ok := a.ownExercise(w, r)
	if !ok {
		return ex, exercises.Segment{}, false
	}
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	var s exercises.Segment
	if err == nil {
		s, err = exercises.GetSegment(r.Context(), a.db, ex.ID, sid)
	}
	if err != nil {
		a.authorError(w, r, err)
		return ex, s, false
	}
	return ex, s, true
}

// authorError answers an error of the exercises package.
func (a *app) authorError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, exercises.ErrNotFound), errors.Is(err, strconv.ErrSyntax):
		a.notFound(w, r)
	case errors.Is(err, exercises.ErrNotDraft): // published: edits are refused (D18)
		a.renderError(w, r, http.StatusForbidden)
	case errors.Is(err, exercises.ErrBusy):
		a.renderError(w, r, http.StatusConflict)
	default:
		a.serverError(w, r, err)
	}
}

// renderEditor writes the exercise page, changed by edit if not nil.
func (a *app) renderEditor(w http.ResponseWriter, r *http.Request, status int, ex exercises.Exercise, edit func(*editorData)) {
	a.renderEditorPart(w, r, status, ex, "", edit)
}

// renderEditorPart writes a block of the exercise page, or the whole page
// if block is "".
func (a *app) renderEditorPart(w http.ResponseWriter, r *http.Request, status int, ex exercises.Exercise, block string, edit func(*editorData)) {
	d, err := a.editorData(r, ex)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if edit != nil {
		edit(&d)
	}
	if block == "" {
		a.render(w, r, status, "exercise", d)
		return
	}
	a.renderFragment(w, r, status, "exercise", block, d)
}

// renderSegment writes one segment with htmx, else the whole page; edit
// changes the segment's view, if not nil.
func (a *app) renderSegment(w http.ResponseWriter, r *http.Request, status int, ex exercises.Exercise, sid int64, edit func(*segmentView)) {
	d, err := a.editorData(r, ex)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	i := slices.IndexFunc(d.Segments, func(v segmentView) bool { return v.ID == sid })
	if i < 0 {
		a.notFound(w, r)
		return
	}
	if edit != nil {
		edit(&d.Segments[i])
	}
	if isHTMX(r) {
		a.renderFragment(w, r, status, "exercise", "segment-fragment", d.Segments[i])
		return
	}
	a.render(w, r, status, "exercise", d)
}

// editorData reads what the exercise page shows, from the database: the
// exercise again, as it may have changed since ownExercise.
func (a *app) editorData(r *http.Request, ex exercises.Exercise) (editorData, error) {
	ex, err := exercises.Get(r.Context(), a.db, ex.ID)
	if err != nil {
		return editorData{}, err
	}
	segs, err := exercises.Segments(r.Context(), a.db, ex.ID)
	if err != nil {
		return editorData{}, err
	}
	s := a.settings.Get()
	p := s.Params
	draft := ex.Status == exercises.Draft
	recMax := int(p.AuthorRecordingMax() / time.Second)
	d := editorData{
		Exercise:     ex,
		Draft:        draft,
		VoiceMissing: draft && s.TTS[ex.Voice].Endpoint == "",
		Form:         a.exerciseForm(ex.Title, ex.Description, ex.Voice, nil),
		RecordingMax: recMax,
		Add: addForm{Base: exercisePath(ex.ID), Max: p.SegmentsMax(), TextMax: p.SegmentTextMax(),
			Full: len(segs) >= p.SegmentsMax()},
	}
	acc, _ := signedIn(r)
	for i, s := range segs {
		// Why TTS failed names the engine's address and quotes its reply:
		// for the admin, who configures the engines; an author sees only
		// that it failed (D190). The log has it too.
		if !acc.IsAdmin() {
			s.Error = ""
		}
		d.Segments = append(d.Segments, segmentView{
			Segment:      s,
			Base:         fmt.Sprintf("%s/segments/%d", exercisePath(ex.ID), s.ID),
			Draft:        draft,
			First:        i == 0,
			Last:         i == len(segs)-1,
			Poll:         int(p.TTSPollInterval() / time.Second),
			TextMax:      p.SegmentTextMax(),
			RecordingMax: recMax,
		})
	}
	return d, nil
}

func (a *app) exerciseForm(title, description, voice string, errs map[string]settings.FieldError) exerciseForm {
	p := a.settings.Get().Params
	return exerciseForm{Title: title, Description: description, Voice: voice, Errors: errs,
		Voices: settings.Voices, TitleMax: p.TitleMax(), DescriptionMax: p.DescriptionMax()}
}

// checkExerciseForm reads and checks an exercise's fields (FR-AUT-03).
func (a *app) checkExerciseForm(r *http.Request) (title, description, voice string, errs map[string]settings.FieldError) {
	p := a.settings.Get().Params
	title = strings.TrimSpace(r.PostFormValue("title"))
	description = strings.TrimSpace(r.PostFormValue("description"))
	voice = r.PostFormValue("voice")
	errs = map[string]settings.FieldError{}
	switch n := utf8.RuneCountInString(title); {
	case n == 0:
		errs["title"] = settings.FieldError{Field: "title", Key: "author.error.title_required"}
	case n > p.TitleMax():
		errs["title"] = settings.FieldError{Field: "title", Key: "author.error.too_long", Max: strconv.Itoa(p.TitleMax())}
	}
	if utf8.RuneCountInString(description) > p.DescriptionMax() {
		errs["description"] = settings.FieldError{Field: "description", Key: "author.error.too_long",
			Max: strconv.Itoa(p.DescriptionMax())}
	}
	if !slices.Contains(settings.Voices, voice) {
		voice = exercises.DefaultVoice
	}
	return title, description, voice, errs
}

// checkText returns a segment's text with its white space collapsed, and
// the message key of what is wrong with it, if anything (FR-AUT-06).
func checkText(raw string, max int) (string, string) {
	text := strings.Join(strings.Fields(raw), " ")
	switch {
	case text == "":
		return text, "author.error.text_required"
	case utf8.RuneCountInString(text) > max:
		return text, "author.error.text_too_long"
	case !hasWords(text):
		return text, "author.error.no_words"
	}
	return text, ""
}

// hasWords reports whether text has a word left after normalisation
// (FR-SCO-05): a letter or a digit, as normalisation removes only
// punctuation and spaces (D110).
func hasWords(text string) bool {
	return strings.IndexFunc(text, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }) >= 0
}

func exercisePath(id int64) string {
	return fmt.Sprintf("/author/exercises/%d", id)
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}
