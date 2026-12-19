package server

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
)

// First-install setup (FR-ACC-15…18, D30, D57, D74, D127).

// newSetupSecret returns a new random secret for the setup path: 130 bits
// (NFR-SEC-02).
func newSetupSecret() string {
	return rand.Text()
}

func setupPath(secret string) string {
	return "/setup/" + secret
}

// setupGate shows the "setup in progress" page, S16, on every route but the
// setup URL, static files, robots.txt and /health until setup is finished
// (FR-ACC-15, 06.02, D143). The status is 503: the site isn't available yet.
func (a *app) setupGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if a.setupDone.Load() || p == "/health" || p == "/robots.txt" ||
			strings.HasPrefix(p, "/static/") || strings.HasPrefix(p, "/setup/") {
			next.ServeHTTP(w, r)
			return
		}
		a.render(w, r, http.StatusServiceUnavailable, "setup-progress", nil)
	})
}

// validSetupSecret reports whether the setup URL works with this secret:
// setup isn't finished and the secret is this start's (FR-ACC-16, 18).
func (a *app) validSetupSecret(secret string) bool {
	return !a.setupDone.Load() &&
		subtle.ConstantTimeCompare([]byte(secret), []byte(a.setupSecret)) == 1
}

// setupForm is the data of the setup page.
type setupForm struct {
	Email   string
	Invalid bool // the email isn't valid
}

// setupPage shows the admin email form, S15 (FR-ACC-17). With a wrong
// secret, or once setup is finished, the setup URL is a 404 (06.02).
func (a *app) setupPage(w http.ResponseWriter, r *http.Request) {
	if !a.validSetupSecret(r.PathValue("secret")) {
		a.notFound(w, r)
		return
	}
	a.render(w, r, http.StatusOK, "setup", setupForm{})
}

// createAdmin creates the admin account, signs the admin in and sends them
// to the settings panel (FR-ACC-17, 18). No email is sent (D74).
func (a *app) createAdmin(w http.ResponseWriter, r *http.Request) {
	if !a.validSetupSecret(r.PathValue("secret")) {
		a.notFound(w, r)
		return
	}
	email := strings.TrimSpace(r.PostFormValue("email"))
	if !accounts.ValidEmail(email) {
		a.render(w, r, http.StatusBadRequest, "setup", setupForm{Email: email, Invalid: true})
		return
	}

	// The admin and its session in one transaction: setup never ends with
	// an admin who isn't signed in.
	ctx := r.Context()
	now := time.Now()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	id, err := accounts.CreateAdmin(ctx, tx, email, now)
	if errors.Is(err, accounts.ErrAdminExists) {
		// Another request finished setup first.
		a.setupDone.Store(true)
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	lifetime := a.settings.Get().Params.SessionLifetime()
	token, err := accounts.NewSession(ctx, tx, id, now, lifetime)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}

	a.setupDone.Store(true)
	a.logger.Info("setup finished: admin account created")
	setSessionCookie(w, token, lifetime)
	http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
}
