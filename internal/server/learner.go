package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/duddo/speech-shadowing/internal/learners"
)

// The learner cookie (FR-LRN-03…05, D43). It is set only by Start
// (FR-LRN-02, D46): browsing sets no cookie.

// learnerCookie holds the learner token (06.02). It is separate from the
// account session.
const learnerCookie = "learner"

// setLearnerCookie sets the learner cookie, for the months of the appendix
// A parameter (FR-LRN-04).
func (a *app) setLearnerCookie(w http.ResponseWriter, token string) {
	setCookie(w, &http.Cookie{
		Name:     learnerCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   monthsInSeconds(time.Now(), a.settings.Get().Params.LearnerCookieMonths()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearLearnerCookie(w http.ResponseWriter) {
	setCookie(w, &http.Cookie{
		Name:     learnerCookie,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

type learnerKey struct{}

// currentLearner returns the learner of this request, if any.
func currentLearner(r *http.Request) (learners.Learner, bool) {
	l, ok := r.Context().Value(learnerKey{}).(learners.Learner)
	return l, ok
}

// loadLearner finds the learner of the learner cookie, if there is one, and
// puts it in the request's context for currentLearner. It renews the cookie
// as the learner's activity is recorded (FR-LRN-04, 11). A cookie with an
// unknown token is cleared, with no error shown: the visitor is new again
// (FR-LRN-05, D11). On a path of cookieFree it neither renews nor clears.
func (a *app) loadLearner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(learnerCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		write := !cookieFree(r.URL.Path)
		l, renewed, err := learners.ByToken(r.Context(), a.db, c.Value, time.Now(), write)
		switch {
		case errors.Is(err, learners.ErrNotFound):
			if write {
				clearLearnerCookie(w)
			}
		case err != nil:
			a.serverError(w, r, err)
			return
		default:
			if renewed {
				a.setLearnerCookie(w, c.Value)
			}
			r = r.WithContext(context.WithValue(r.Context(), learnerKey{}, l))
		}
		next.ServeHTTP(w, r)
	})
}
