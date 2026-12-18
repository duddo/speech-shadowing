package server

import (
	"errors"
	"net/http"

	"github.com/duddo/speech-shadowing/internal/learners"
	"github.com/duddo/speech-shadowing/internal/progress"
)

// A learner's own pages (L in 06.02): My progress (S5, FR-PRG), the
// profile with the nickname (S6, FR-LRN-07…09) and "forget me" (S7,
// FR-LRN-10).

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

// progressData is what My progress shows (S5).
type progressData struct {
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

// progressPage shows My progress (FR-PRG-01…06): every exercise is listed
// at once, and expanded with <details>, with no further request (06.02).
func (a *app) progressPage(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	history, err := progress.History(r.Context(), a.db, l.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var d progressData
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
	a.render(w, r, http.StatusOK, "progress", d)
}

// profileData is what the profile shows (S6).
type profileData struct {
	Nickname string // as typed, when refused; else the current one
	ErrorKey string // message key: why the nickname was refused
	Saved    bool   // after a change
	Min, Max int    // the nickname's length limits (FR-LRN-07)
}

// profile shows the nickname with its form, and the "forget me" link (S6).
func (a *app) profile(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	a.render(w, r, http.StatusOK, "profile", a.profileData(l.Nickname, "", r.URL.Query().Get("saved") == "1"))
}

func (a *app) profileData(nickname, errorKey string, saved bool) profileData {
	p := a.settings.Get().Params
	return profileData{Nickname: nickname, ErrorKey: errorKey, Saved: saved, Min: p.NicknameMin(), Max: p.NicknameMax()}
}

// nicknameErrors maps why a nickname was refused to its message (S6).
var nicknameErrors = map[error]string{
	learners.ErrNicknameCharacters: "profile.error.characters",
	learners.ErrNicknameLength:     "profile.error.length",
	learners.ErrNicknameOffensive:  "profile.error.offensive",
	learners.ErrNicknameTaken:      "profile.error.taken",
}

// setNickname changes the nickname (FR-LRN-07…09). htmx gets the form
// back, with the new nickname or the error, and the header's nickname
// changes with it; without htmx, a change goes back to the profile, and an
// error shows the page again.
func (a *app) setNickname(w http.ResponseWriter, r *http.Request, l learners.Learner) {
	p := a.settings.Get().Params
	nickname, err := learners.SetNickname(r.Context(), a.db, l.ID, r.PostFormValue("nickname"), p.NicknameMin(), p.NicknameMax())
	key := nicknameErrors[err]
	switch {
	case key != "":
		if isHTMX(r) {
			a.renderFragment(w, r, http.StatusBadRequest, "profile", "nickname-form", a.profileData(nickname, key, false))
		} else {
			a.render(w, r, http.StatusBadRequest, "profile", a.profileData(nickname, key, false))
		}
	case errors.Is(err, learners.ErrNotFound): // forgotten meanwhile
		clearLearnerCookie(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case err != nil:
		a.serverError(w, r, err)
	case isHTMX(r):
		// The header still shows the old nickname: the fragment replaces
		// it too, out of band.
		a.renderFragment(w, r, http.StatusOK, "profile", "nickname-saved", a.profileData(nickname, "", true))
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
