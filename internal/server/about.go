package server

import (
	"net/http"
	"time"
)

// The static pages (D91): About, with the privacy notes, contacts and the
// accessibility goal (S18, D86, D97, D157), and the author terms (S19,
// D156). Their texts are files, one per language (contentPages).

// aboutData is what the About page's text may quote from the settings, so
// that the periods it states are the ones in force (NFR-PRIV-01, D151).
type aboutData struct {
	InactivityMonths    int // learners are deleted after this (FR-LRN-11)
	LearnerCookieMonths int // FR-LRN-04
	LangCookieMonths    int // the language and theme cookies (D141, D184)
	SessionDays         int // account sessions (D141)
}

func (a *app) about(w http.ResponseWriter, r *http.Request) {
	p := a.settings.Get().Params
	a.render(w, r, http.StatusOK, "about", aboutData{
		InactivityMonths:    p.LearnerInactivityMonths(),
		LearnerCookieMonths: p.LearnerCookieMonths(),
		LangCookieMonths:    p.LangCookieMonths(),
		SessionDays:         int(p.SessionLifetime() / (24 * time.Hour)),
	})
}

func (a *app) terms(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "terms", nil)
}
