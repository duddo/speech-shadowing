package server

import (
	"errors"
	"net/http"

	"github.com/duddo/speech-shadowing/internal/learners"
	"github.com/duddo/speech-shadowing/internal/progress"
)

// A learner's own pages (L in 06.02): My progress, with the nickname
// (S5, FR-PRG, FR-LRN-07…09, D195), and "forget me" (S7, FR-LRN-10).

// requireLearner lets only a learner through (L in 06.02). Without one, a
// page goes to the home page and an action gets 403 (D192).
func (a *app) requireLearner(h func(http.ResponseWriter, *http.Request, learners.Learner)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l, ok := currentLearner(r)
		switch {
		case ok:
			h(w, r, l)
		case r.Method == http.MethodGet:
			http.Redirect(w, r, "/", http.StatusSeeOther)
		default:
			a.renderError(w, r, http.StatusForbidden)
		}
	})
}

// progressData is what My progress shows (S5): the nickname form, then
// the exercises practised.
type progressData struct {
	profileData
	Exercises []exerciseProgress
}

type exerciseProgress struct {
	progress.ExerciseHistory
	Shown    percent // the exercise score; not for a deleted exercise
	Segments []segmentProgress
}

type segmentProgress struct {
	progress.SegmentHistory
	Shown    percent // the best score
	Attempts []attemptView
}

type attemptView struct {
	progress.Attempt
	Shown percent
}

// progressPage shows My progress (S5, FR-PRG-01…06): the nickname form,
// then every exercise at once, expanded with <details>, with no further
// request (06.02).
func (a *app) progressPage(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	a.renderProgress(w, r, http.StatusOK, l, a.profileData(l.Nickname, "", r.URL.Query().Get("saved") == "1"))
}

// oldProgress sends the old address of My progress to the new one (D195).
func oldProgress(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/me", http.StatusMovedPermanently)
}

// renderProgress shows My progress with the nickname form in the state
// given.
func (a *app) renderProgress(w http.ResponseWriter, r *http.Request, status int, l learners.Learner, form profileData) {
	history, err := progress.History(r.Context(), a.db, l.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	d := progressData{profileData: form}
	for _, ex := range history {
		ev := exerciseProgress{ExerciseHistory: ex, Shown: a.percent(ex.Score)}
		for _, s := range ex.Segments {
			sv := segmentProgress{SegmentHistory: s, Shown: a.percent(s.Best)}
			for _, at := range s.Attempts {
				sv.Attempts = append(sv.Attempts, attemptView{Attempt: at, Shown: a.percent(at.Score)})
			}
			ev.Segments = append(ev.Segments, sv)
		}
		d.Exercises = append(d.Exercises, ev)
	}
	a.render(w, r, status, "progress", d)
}

// profileData is what the nickname form shows (S5).
type profileData struct {
	Nickname string // as typed, when refused; else the current one
	ErrorKey string // message key: why the nickname was refused
	Saved    bool   // after a change
	Min, Max int    // the nickname's length limits (FR-LRN-07)
}

func (a *app) profileData(nickname, errorKey string, saved bool) profileData {
	p := a.settings.Get().Params
	return profileData{Nickname: nickname, ErrorKey: errorKey, Saved: saved, Min: p.NicknameMin(), Max: p.NicknameMax()}
}

// nicknameErrors maps why a nickname was refused to its message (S5).
var nicknameErrors = map[error]string{
	learners.ErrNicknameCharacters: "profile.error.characters",
	learners.ErrNicknameLength:     "profile.error.length",
	learners.ErrNicknameOffensive:  "profile.error.offensive",
	learners.ErrNicknameTaken:      "profile.error.taken",
}

// setNickname changes the nickname (FR-LRN-07…09). htmx gets the form
// back, with the new nickname or the error; without htmx, a change goes
// back to My progress, and an error shows the page again.
func (a *app) setNickname(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	p := a.settings.Get().Params
	nickname, err := learners.SetNickname(r.Context(), a.db, l.ID, r.PostFormValue("nickname"), p.NicknameMin(), p.NicknameMax())
	key := nicknameErrors[err]
	switch {
	case key != "":
		if isHTMX(r) {
			a.renderFragment(w, r, http.StatusBadRequest, "progress", "nickname-form", a.profileData(nickname, key, false))
		} else {
			a.renderProgress(w, r, http.StatusBadRequest, l, a.profileData(nickname, key, false))
		}
	case errors.Is(err, learners.ErrNotFound): // forgotten meanwhile
		clearLearnerCookie(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case err != nil:
		a.serverError(w, r, err)
	case isHTMX(r):
		a.renderFragment(w, r, http.StatusOK, "progress", "nickname-form", a.profileData(nickname, "", true))
	default:
		http.Redirect(w, r, "/me?saved=1", http.StatusSeeOther)
	}
}

// forgetPage asks to confirm "forget me" on its own page (S7, FR-LRN-10).
func (a *app) forgetPage(w http.ResponseWriter, r *http.Request, _ learners.Learner) {
	a.render(w, r, http.StatusOK, "forget", nil)
}

// forget deletes the learner and all their attempts, clears the cookie,
// and goes to the home page: the next visit starts as a new learner
// (FR-LRN-10, D22).
func (a *app) forget(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	if err := learners.Forget(r.Context(), a.db, l.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.logger.Info("learner forgotten") // no nickname: personal data (D93)
	clearLearnerCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
