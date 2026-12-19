package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/i18n"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// Sign-in by magic link: the sign-in page S8 and the link page S9
// (FR-ACC-03…08, D53, D54).

// signInData is what the sign-in page shows.
type signInData struct {
	Available bool // email features are on (FR-ACC-19)
	Email     string
	Invalid   bool // the email isn't valid
	Sent      bool // ?sent=1: a request was just made
	Limited   bool // too many requests (FR-ACC-05)
}

func (a *app) signInPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "sign-in", signInData{
		Available: a.settings.Get().EmailReady(),
		Sent:      r.URL.Query().Get("sent") == "1",
	})
}

// signInReplyTime is how long the reply to a sign-in request takes, at
// least, whether or not the email has an account (D190): creating a link
// takes longer than finding none.
const signInReplyTime = 300 * time.Millisecond

// requestLink handles the sign-in form. It emails a link if the email
// belongs to an account that may sign in, and gives the same reply either
// way, in the same time, so nobody can find out which emails have accounts
// (FR-ACC-03). The email is sent after the reply, for the same reason
// (D172).
func (a *app) requestLink(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s := a.settings.Get()
	if !s.EmailReady() {
		a.render(w, r, http.StatusServiceUnavailable, "sign-in", signInData{})
		return
	}
	addr := strings.TrimSpace(r.PostFormValue("email"))
	data := signInData{Available: true, Email: addr}
	if !accounts.ValidEmail(addr) {
		data.Invalid = true
		a.render(w, r, http.StatusBadRequest, "sign-in", data)
		return
	}
	now := time.Now()
	if !a.limiter.allow(now, s.Params.SignInPerHour(), "ip:"+ipKey(clientIP(r)), "email:"+strings.ToLower(addr)) {
		data.Limited = true
		a.render(w, r, http.StatusTooManyRequests, "sign-in", data)
		return
	}

	validity := s.Params.MagicLinkValidity()
	token, to, err := accounts.SignInLink(r.Context(), a.db, addr, now, validity)
	switch {
	case errors.Is(err, accounts.ErrNoAccount):
		// No email, and the same reply.
	case err != nil:
		a.serverError(w, r, err)
		return
	default:
		msg, err := signInEmail(requestLang(a.catalog, r), to, s.General.PublicURL+authPath(token), validity)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		a.sendInBackground(s, msg, "sign-in")
	}
	if wait := signInReplyTime - time.Since(start); wait > 0 {
		a.sleep(wait)
	}
	http.Redirect(w, r, "/sign-in?sent=1", http.StatusSeeOther)
}

// authPath is the path of a sign-in link, the page S9.
func authPath(token string) string {
	return "/auth/" + token
}

// signInEmail writes the sign-in email in the language of whoever asked
// for it (06.05, FR-I18N-07).
func signInEmail(lang *i18n.Lang, to, link string, validity time.Duration) (email.Message, error) {
	subject, err := lang.T("email.sign_in.subject")
	if err != nil {
		return email.Message{}, err
	}
	body, err := lang.T("email.sign_in.body", "link", link, "minutes", int(validity/time.Minute))
	if err != nil {
		return email.Message{}, err
	}
	return email.Message{To: to, Subject: subject, Body: body}, nil
}

// sendInBackground sends an email after the reply has gone. A failure is
// only logged: whoever asked has had the same reply anyway (D172). On
// shutdown, the server waits for the emails being sent (D89).
func (a *app) sendInBackground(s *settings.Settings, msg email.Message, kind string) {
	srv := email.Server{SMTP: s.SMTP, PublicURL: s.General.PublicURL, Timeout: s.Params.ExternalTimeout()}
	a.background.Go(func() {
		if err := a.sendEmail(context.Background(), srv, msg); err != nil {
			a.logger.Warn("email failed", "kind", kind, "err", email.Redact(err.Error()))
			return
		}
		a.logger.Info("email sent", "kind", kind)
	})
}

// linkData is what the link page shows.
type linkData struct {
	Valid bool // the link works: show the "Sign in" button
	// Invited: the account is invited, so signing in accepts the author
	// terms; the page links to them (FR-ACC-07, D156).
	Invited bool
}

// linkPage shows the "Sign in" button of a link that works, or the error
// with "Send a new link" (S9). It doesn't use the link (FR-ACC-07, D54).
func (a *app) linkPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // the URL holds the token
	link, err := accounts.CheckLink(r.Context(), a.db, r.PathValue("token"), time.Now())
	switch {
	case errors.Is(err, accounts.ErrInvalidLink):
		a.render(w, r, http.StatusNotFound, "auth", linkData{})
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.render(w, r, http.StatusOK, "auth", linkData{Valid: true, Invited: link.Status == accounts.StatusInvited})
	}
}

// useLink signs this browser in with the link, whichever browser asked for
// it (FR-ACC-06, 08). A session the browser had already ends.
func (a *app) useLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	lifetime := a.settings.Get().Params.SessionLifetime()
	session, acc, purpose, err := accounts.UseLink(ctx, a.db, r.PathValue("token"), time.Now(), lifetime)
	if errors.Is(err, accounts.ErrInvalidLink) {
		a.render(w, r, http.StatusNotFound, "auth", linkData{})
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := accounts.EndSession(ctx, a.db, c.Value); err != nil {
			a.logger.Error("end the previous session", "err", err)
		}
	}
	// Logs the use of a recovery link too (FR-ACC-20).
	a.logger.Info("signed in with a link", "purpose", purpose, "role", acc.Role)
	setSessionCookie(w, session, lifetime)
	http.Redirect(w, r, "/author", http.StatusSeeOther)
}
