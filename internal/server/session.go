package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
)

// Account sessions and role checks (FR-ACC-09, 10; D121).

// setCookie sets a cookie on the response, and makes the response one that
// no cache stores: a cache could give the cookie, a session token, to
// another client. Every cookie is written through it.
func setCookie(w http.ResponseWriter, c *http.Cookie) {
	http.SetCookie(w, c)
	w.Header().Set("Cache-Control", "no-store")
}

// cookieFree reports whether the response to a request for path must
// carry no cookie: static files, robots.txt and reference audio, which
// caches keep and give to anyone. The middleware still finds the account
// and the learner there, but renews and clears nothing.
func cookieFree(path string) bool {
	return strings.HasPrefix(path, "/static/") || path == "/robots.txt" || strings.HasPrefix(path, "/audio/")
}

// sessionCookie holds the account session token (06.02, FR-ACC-09). It is
// separate from the learner cookie.
const sessionCookie = "session"

// setSessionCookie sets the session cookie, to last as long as the session
// in the database.
func setSessionCookie(w http.ResponseWriter, token string, lifetime time.Duration) {
	setCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(lifetime / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	setCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

type accountKey struct{}

// signedIn returns the account signed in on this request, if any.
func signedIn(r *http.Request) (accounts.Account, bool) {
	acc, ok := r.Context().Value(accountKey{}).(accounts.Account)
	return acc, ok
}

// loadSession finds the account of the session cookie, if there is one, and
// puts it in the request's context for signedIn. It renews the cookie
// together with the session (D141). A cookie whose session is gone (expired,
// signed out, account no longer active) is cleared. On a path of
// cookieFree it neither renews nor clears.
func (a *app) loadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		write := !cookieFree(r.URL.Path)
		lifetime := a.settings.Get().Params.SessionLifetime()
		acc, renewed, err := accounts.SessionAccount(r.Context(), a.db, c.Value, time.Now(), lifetime, write)
		switch {
		case errors.Is(err, accounts.ErrNoSession):
			if write {
				clearSessionCookie(w)
			}
		case err != nil:
			a.serverError(w, r, err)
			return
		default:
			if renewed {
				setSessionCookie(w, c.Value, lifetime)
			}
			r = r.WithContext(context.WithValue(r.Context(), accountKey{}, acc))
		}
		next.ServeHTTP(w, r)
	})
}

// requireAccount lets only a signed-in author or admin through (A in
// 06.02); anyone else gets 403.
func (a *app) requireAccount(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := signedIn(r); !ok {
			a.renderError(w, r, http.StatusForbidden)
			return
		}
		h(w, r)
	})
}

// requireAdmin lets only the signed-in admin through (AD in 06.02); anyone
// else gets 403.
func (a *app) requireAdmin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if acc, ok := signedIn(r); !ok || !acc.IsAdmin() {
			a.renderError(w, r, http.StatusForbidden)
			return
		}
		h(w, r)
	})
}

// signOut ends the session and goes to the home page (FR-ACC-10).
func (a *app) signOut(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookie)
	if err != nil { // requireAccount found it: can't happen
		a.serverError(w, r, err)
		return
	}
	if err := accounts.EndSession(r.Context(), a.db, c.Value); err != nil {
		a.serverError(w, r, err)
		return
	}
	clearSessionCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
