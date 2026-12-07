package server

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/learners"
)

// The learner's way in (S1, S2): the catalogue on the home page, the
// exercise page, and Start, which creates the learner (FR-CAT, FR-PRA-00,
// FR-LRN-01, 02). No page here sets a cookie, except Start (D46).

// homeData is what the home page shows (S1).
type homeData struct {
	Query   string // the search, ?q=
	Entries []entryView
	// Empty: no exercise is published yet, as opposed to none matching
	// the search (FR-CAT-06).
	Empty bool
}

// entryView is one exercise in the catalogue, with its score as shown.
type entryView struct {
	exercises.Entry
	Shown percent
}

// startData is what the exercise page shows (S2).
type startData struct {
	Exercise exercises.Exercise
	// Preview: a draft, seen by its author or the admin (D49).
	Preview bool
	// CookieMonths: how long the learner cookie lasts, for the line under
	// Start (D151).
	CookieMonths int
}

// home shows the intro and the catalogue, filtered by ?q= (FR-CAT-05). htmx
// sends the search as the learner types, and gets only the list.
func (a *app) home(w http.ResponseWriter, r *http.Request) {
	var learnerID int64
	if l, ok := currentLearner(r); ok {
		learnerID = l.ID
	}
	list, err := exercises.Catalogue(r.Context(), a.db, learnerID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	d := homeData{Query: r.URL.Query().Get("q"), Empty: len(list) == 0}
	for _, e := range exercises.Search(list, d.Query) {
		d.Entries = append(d.Entries, entryView{Entry: e, Shown: a.percent(e.Score)})
	}
	if isHTMX(r) {
		a.renderFragment(w, r, http.StatusOK, "home", "catalogue", d)
		return
	}
	a.render(w, r, http.StatusOK, "home", d)
}

// exerciseStart shows an exercise's page, with "Start exercise"
// (FR-PRA-00).
func (a *app) exerciseStart(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.visibleExercise(w, r)
	if !ok {
		return
	}
	a.render(w, r, http.StatusOK, "start", startData{
		Exercise:     ex,
		Preview:      ex.Status == exercises.Draft,
		CookieMonths: a.settings.Get().Params.LearnerCookieMonths(),
	})
}

// start starts an exercise: it creates the learner and sets the cookie if
// there is none (FR-LRN-02), then opens the first segment. On a draft it is
// the preview of its author or the admin (D130).
func (a *app) start(w http.ResponseWriter, r *http.Request) {
	ex, ok := a.visibleExercise(w, r)
	if !ok {
		return
	}
	if _, ok := currentLearner(r); !ok {
		_, token, err := learners.Create(r.Context(), a.db, time.Now())
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		a.setLearnerCookie(w, token)
		a.logger.Info("learner created") // no nickname: personal data (D93)
	}
	http.Redirect(w, r, fmt.Sprintf("/exercises/%d/segments/1", ex.ID), http.StatusSeeOther)
}

// visibleExercise returns the path's exercise if the visitor may see it: a
// published one, or a draft for its author and the admin (D49). Anything
// else is "not found".
func (a *app) visibleExercise(w http.ResponseWriter, r *http.Request) (exercises.Exercise, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return exercises.Exercise{}, false
	}
	ex, err := exercises.Get(r.Context(), a.db, id)
	acc, signed := signedIn(r)
	switch {
	case errors.Is(err, exercises.ErrNotFound):
		a.notFound(w, r)
		return ex, false
	case err != nil:
		a.serverError(w, r, err)
		return ex, false
	case ex.Status != exercises.Published && !(signed && (ex.AuthorID == acc.ID || acc.IsAdmin())):
		a.notFound(w, r)
		return ex, false
	}
	return ex, true
}

// percent is a score as the learner sees it: a whole percentage and its
// colour (FR-SCO-09, D37).
type percent struct {
	Value  int
	Colour string // "red", "yellow" or "green"
}

// percent returns a score, 0 to 1, as shown: rounded down, so 100 % is only
// a perfect score, and coloured by the value shown (D109), with the
// thresholds of appendix A.
func (a *app) percent(score float64) percent {
	// The small addition keeps a score like 0.57, whose product with 100
	// is 56.99999…, from showing as 56.
	v := int(math.Floor(score*100 + 1e-9))
	p := a.settings.Get().Params
	switch {
	case v <= p.ScoreRedMax():
		return percent{v, "red"}
	case v <= p.ScoreYellowMax():
		return percent{v, "yellow"}
	}
	return percent{v, "green"}
}
