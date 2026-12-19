package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/i18n"
)

// The accounts page S13: the admin invites authors, resends invitations,
// revokes, reinstates and deletes authors (FR-ACC-11…14, D55, D122, D128,
// D200). Actions are plain forms that redirect back to the page, with
// ?done= naming what happened. Emails never go in the URL (D93).

// adminMenu is the admin pages' menu: Accounts, then the settings groups
// (D183, D200).
type adminMenu struct {
	Current string   // "accounts" or the settings group shown
	Groups  []string // the settings groups
}

func newAdminMenu(current string) adminMenu {
	return adminMenu{Current: current, Groups: settingsGroups}
}

// accountsData is what the accounts page shows.
type accountsData struct {
	Menu     adminMenu
	Accounts []accounts.Listed
	// Available: email works, so authors can be invited (FR-ACC-19).
	Available bool
	// The invite form: what was typed, and the message key of a refused
	// email.
	Email    string
	ErrorKey string
	// SendError is why an invitation couldn't be sent: the account is
	// there, and the admin can resend it (FR-ACC-21).
	SendError string
	// Done is what the last action did, from ?done=: a key of doneActions.
	Done string
}

// doneActions are the values of ?done=.
var doneActions = []string{"invited", "resent", "revoked", "reinstated", "deleted"}

func (a *app) accountsPage(w http.ResponseWriter, r *http.Request) {
	done := r.URL.Query().Get("done")
	if !slices.Contains(doneActions, done) {
		done = ""
	}
	a.renderAccounts(w, r, http.StatusOK, accountsData{Done: done})
}

// renderAccounts writes the accounts page with d, completed with the list
// and the menu.
func (a *app) renderAccounts(w http.ResponseWriter, r *http.Request, status int, d accountsData) {
	list, err := accounts.List(r.Context(), a.db)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	d.Accounts = list
	d.Menu = newAdminMenu("accounts")
	d.Available = a.settings.Get().EmailReady()
	a.render(w, r, status, "accounts", d)
}

// invite creates an invited author and emails the invitation (FR-ACC-11).
// The email is sent before the reply: if it fails, the admin sees why and
// can resend (FR-ACC-21).
func (a *app) invite(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	if !s.EmailReady() {
		a.renderAccounts(w, r, http.StatusServiceUnavailable, accountsData{})
		return
	}
	addr := strings.TrimSpace(r.PostFormValue("email"))
	d := accountsData{Email: addr}
	if !accounts.ValidEmail(addr) {
		d.ErrorKey = "accounts.email_invalid"
		a.renderAccounts(w, r, http.StatusBadRequest, d)
		return
	}
	validity := s.Params.InvitationValidity()
	id, token, err := accounts.Invite(r.Context(), a.db, addr, time.Now(), validity)
	if errors.Is(err, accounts.ErrEmailTaken) {
		d.ErrorKey = "accounts.email_taken"
		a.renderAccounts(w, r, http.StatusBadRequest, d)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.logger.Info("author invited", "account", id)
	a.sendInvitation(w, r, addr, token, "invited")
}

// resend emails a new invitation to an invited author (FR-ACC-11).
func (a *app) resend(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	if !s.EmailReady() {
		a.renderAccounts(w, r, http.StatusServiceUnavailable, accountsData{})
		return
	}
	id, ok := a.accountID(w, r)
	if !ok {
		return
	}
	token, to, err := accounts.ResendInvitation(r.Context(), a.db, id, time.Now(), s.Params.InvitationValidity())
	if err != nil {
		a.accountError(w, r, err)
		return
	}
	a.logger.Info("invitation resent", "account", id)
	a.sendInvitation(w, r, to, token, "resent")
}

// sendInvitation emails an invitation link to an author, then goes back to
// the page with ?done=done; or shows the page with why it failed.
func (a *app) sendInvitation(w http.ResponseWriter, r *http.Request, to, token, done string) {
	s := a.settings.Get()
	msg, err := invitationEmail(requestLang(a.catalog, r), to, s.General.PublicURL, token, s.Params.InvitationValidity())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	srv := email.Server{SMTP: s.SMTP, PublicURL: s.General.PublicURL, Timeout: s.Params.ExternalTimeout()}
	if err := a.sendEmail(r.Context(), srv, msg); err != nil {
		a.logger.Warn("email failed", "kind", "invitation", "err", email.Redact(err.Error()))
		// The page itself is the answer to the POST: reloading it would
		// send the form again, which then says the email is taken.
		a.renderAccounts(w, r, http.StatusOK, accountsData{SendError: err.Error()})
		return
	}
	a.logger.Info("email sent", "kind", "invitation")
	http.Redirect(w, r, "/admin/accounts?done="+done, http.StatusSeeOther)
}

// invitationEmail writes the invitation in the language of the admin who
// sends it (06.05, FR-I18N-07). Who invited isn't named (D159).
func invitationEmail(lang *i18n.Lang, to, publicURL, token string, validity time.Duration) (email.Message, error) {
	subject, err := lang.T("email.invitation.subject")
	if err != nil {
		return email.Message{}, err
	}
	body, err := lang.T("email.invitation.body",
		"link", publicURL+authPath(token),
		"days", int(validity/(24*time.Hour)),
		"terms", publicURL+"/terms")
	if err != nil {
		return email.Message{}, err
	}
	return email.Message{To: to, Subject: subject, Body: body}, nil
}

// revoke revokes an author, or cancels an invitation (FR-ACC-13, D200).
// The page asks first.
func (a *app) revoke(w http.ResponseWriter, r *http.Request) {
	a.accountAction(w, r, accounts.Revoke, "revoked")
}

// reinstate makes a revoked author active again (FR-ACC-13, D122).
func (a *app) reinstate(w http.ResponseWriter, r *http.Request) {
	a.accountAction(w, r, accounts.Reinstate, "reinstated")
}

// deleteAccount deletes a revoked author with no exercises (FR-ACC-13,
// D128). The page asks first.
func (a *app) deleteAccount(w http.ResponseWriter, r *http.Request) {
	a.accountAction(w, r, accounts.Delete, "deleted")
}

// accountAction runs an action on the path's account, logs it and goes
// back to the page.
func (a *app) accountAction(w http.ResponseWriter, r *http.Request, action func(context.Context, *sql.DB, int64) error, done string) {
	id, ok := a.accountID(w, r)
	if !ok {
		return
	}
	if err := action(r.Context(), a.db, id); err != nil {
		a.accountError(w, r, err)
		return
	}
	a.logger.Info("account "+done, "account", id)
	http.Redirect(w, r, "/admin/accounts?done="+done, http.StatusSeeOther)
}

// accountID returns the path's account id, or answers 404.
func (a *app) accountID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("aid"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return 0, false
	}
	return id, true
}

// accountError answers an error of an account action: 404 for no such
// account; 403 for an action the account doesn't allow, e.g. on the admin
// (FR-ACC-14), or deleting an author with exercises (D128). The page
// offers only the actions allowed, so these come from an old page or a
// hand-made request.
func (a *app) accountError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		a.notFound(w, r)
	case errors.Is(err, accounts.ErrNotAllowed), errors.Is(err, accounts.ErrHasExercises):
		a.renderError(w, r, http.StatusForbidden)
	default:
		a.serverError(w, r, err)
	}
}
