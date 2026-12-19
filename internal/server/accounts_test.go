package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/exercises"
)

// adminToken returns a new session token of the admin, account 1.
func adminToken(t *testing.T, db *sql.DB) string {
	t.Helper()
	token, err := accounts.NewSession(context.Background(), db, 1, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// newAuthor creates an active author and returns its id and a session
// token.
func newAuthor(t *testing.T, db *sql.DB, addr string) (int64, string) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO accounts (email, role, status, created_at) VALUES (?, 'author', 'active', 0)`, addr)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	token, err := accounts.NewSession(context.Background(), db, id, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	return id, token
}

// accountStatus returns an account's status, or "" if it doesn't exist.
func accountStatus(t *testing.T, db *sql.DB, addr string) string {
	t.Helper()
	var status string
	err := db.QueryRow("SELECT status FROM accounts WHERE email = ?", addr).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	return status
}

// lastLink returns the path of the sign-in link in the last email sent.
func lastLink(t *testing.T, m *mailbox) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("no email sent")
	}
	match := linkPath.FindStringSubmatch(m.sent[len(m.sent)-1].Body)
	if match == nil {
		t.Fatalf("no link in:\n%s", m.sent[len(m.sent)-1].Body)
	}
	return match[1]
}

// TestInvitation follows an author from the invitation to signing in:
// the email (06.05), the author terms on the link page (FR-ACC-07), resend
// (FR-ACC-11).
func TestInvitation(t *testing.T) {
	a, h, m := newSignInApp(t)
	admin := adminToken(t, a.db)
	const addr = "new.author@example.org"

	rec := do(h, "POST", "/admin/accounts", admin, url.Values{"email": {"not an email"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Enter a valid email address") {
		t.Errorf("invite an invalid email: status %d", rec.Code)
	}
	rec = do(h, "POST", "/admin/accounts", admin, url.Values{"email": {" " + addr + " "}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/accounts?done=invited" {
		t.Fatalf("invite: status %d, Location %q:\n%s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	if got := accountStatus(t, a.db, addr); got != accounts.StatusInvited {
		t.Errorf("account status %q, want invited", got)
	}
	msg := m.sent[0]
	if msg.To != addr || msg.Subject != "[Speech Shadowing] You're invited to write exercises" {
		t.Errorf("email to %q, subject %q", msg.To, msg.Subject)
	}
	for _, want := range []string{"within 7 days", "\nhttps://shadowing.example.org/terms\n", "If you didn't expect"} {
		if !strings.Contains(msg.Body, want) {
			t.Errorf("the invitation doesn't say %q:\n%s", want, msg.Body)
		}
	}
	if strings.Contains(msg.Body, "admin@example.org") {
		t.Error("the invitation names the admin (D159)")
	}
	first := lastLink(t, m)

	// The same email, case ignored, can't be invited twice.
	rec = do(h, "POST", "/admin/accounts", admin, url.Values{"email": {"New.Author@example.org"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "already has an account") {
		t.Errorf("invite a taken email: status %d", rec.Code)
	}

	// The page lists it, with Resend and Revoke.
	body := do(h, "GET", "/admin/accounts?done=invited", admin, nil).Body.String()
	for _, want := range []string{addr, "Invitation sent.", "Invited", "/admin/accounts/2/resend", "/admin/accounts/2/revoke", "Never"} {
		if !strings.Contains(body, want) {
			t.Errorf("the accounts page doesn't show %q", want)
		}
	}

	// Resend: a new link, and the old one stops working (D129).
	rec = do(h, "POST", "/admin/accounts/2/resend", admin, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("resend: status %d", rec.Code)
	}
	second := lastLink(t, m)
	if rec := do(h, "GET", first, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("the first link after resend: status %d, want 404", rec.Code)
	}

	// The invitation's page links to the terms; signing in accepts them.
	rec = do(h, "GET", second, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<a href="/terms">`) {
		t.Errorf("the invitation's page: status %d, want 200 with the terms link", rec.Code)
	}
	rec = do(h, "POST", second, "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/author" {
		t.Fatalf("sign in: status %d", rec.Code)
	}
	if got := accountStatus(t, a.db, addr); got != accounts.StatusActive {
		t.Errorf("account status after signing in %q, want active", got)
	}
	if rec := do(h, "GET", "/author", sessionToken(rec), nil); rec.Code != http.StatusOK {
		t.Errorf("My exercises for the new author: status %d", rec.Code)
	}

	// An active author's sign-in link doesn't mention the terms, and there
	// is no invitation to resend.
	requestLink(a, h, addr, "192.0.2.1", "en")
	if body := do(h, "GET", lastLink(t, m), "", nil).Body.String(); strings.Contains(body, `href="/terms"`) {
		t.Error("an active author's link page shows the terms notice")
	}
	if rec := do(h, "POST", "/admin/accounts/2/resend", admin, nil); rec.Code != http.StatusForbidden {
		t.Errorf("resend to an active author: status %d, want 403", rec.Code)
	}
}

// TestInvitationEmailFails checks that a failed invitation keeps the
// account and says why (FR-ACC-21).
func TestInvitationEmailFails(t *testing.T) {
	a, h, _ := newSignInApp(t)
	a.sendEmail = func(context.Context, email.Server, email.Message) error {
		return errors.New("connection: refused")
	}
	rec := do(h, "POST", "/admin/accounts", adminToken(t, a.db), url.Values{"email": {"b@example.org"}})
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "be sent: connection: refused") ||
		!strings.Contains(body, "/admin/accounts/2/resend") {
		t.Errorf("failed invitation: status %d:\n%s", rec.Code, body)
	}
	if got := accountStatus(t, a.db, "b@example.org"); got != accounts.StatusInvited {
		t.Errorf("account status %q, want invited", got)
	}
}

// TestInvitationUnavailable checks that inviting waits for email (FR-ACC-19).
func TestInvitationUnavailable(t *testing.T) {
	a, h, admin := newAdminApp(t)
	if body := do(h, "GET", "/admin/accounts", admin, nil).Body.String(); strings.Contains(body, `action="/admin/accounts"`) ||
		!strings.Contains(body, "Invitations are disabled") {
		t.Error("the invite form shows while email isn't set up")
	}
	if rec := do(h, "POST", "/admin/accounts", admin, url.Values{"email": {"b@example.org"}}); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("invite without email: status %d, want 503", rec.Code)
	}
	if got := accountStatus(t, a.db, "b@example.org"); got != "" {
		t.Errorf("an account was created without email: %q", got)
	}
}

// TestRevokeReinstateDelete follows FR-ACC-13: revoking ends sessions and
// links and keeps the exercises (D55); reinstating gives them back (D122);
// only a revoked author without exercises can be deleted (D128); an
// invitation can be revoked too (D200).
func TestRevokeReinstateDelete(t *testing.T) {
	a, h, m := newSignInApp(t)
	ctx := context.Background()
	admin := adminToken(t, a.db)
	id, author := newAuthor(t, a.db, "author@example.org")
	aid := "/admin/accounts/" + strconv.FormatInt(id, 10)
	ex, err := exercises.Create(ctx, a.db, id, "Mine", "", exercises.DefaultVoice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	page := exercisePath(ex)
	requestLink(a, h, "author@example.org", "192.0.2.1", "en")
	link := lastLink(t, m)

	if rec := do(h, "POST", aid+"/revoke", admin, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("revoke: status %d", rec.Code)
	}
	if rec := do(h, "GET", "/author", author, nil); rec.Code != http.StatusForbidden {
		t.Errorf("the revoked author's session: status %d, want 403", rec.Code)
	}
	if rec := do(h, "GET", link, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("the revoked author's link: status %d, want 404", rec.Code)
	}
	if rec := do(h, "GET", page, admin, nil); rec.Code != http.StatusOK {
		t.Errorf("the admin on a revoked author's exercise: status %d, want 200", rec.Code)
	}
	body := do(h, "GET", "/admin/accounts", admin, nil).Body.String()
	if !strings.Contains(body, aid+"/reinstate") || strings.Contains(body, aid+"/delete") {
		t.Error("a revoked author with exercises: want Reinstate and no Delete")
	}
	if rec := do(h, "POST", aid+"/delete", admin, nil); rec.Code != http.StatusForbidden {
		t.Errorf("delete an author with exercises: status %d, want 403", rec.Code)
	}

	// Reinstated, the author signs in as usual and has the exercise back.
	if rec := do(h, "POST", aid+"/reinstate", admin, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("reinstate: status %d", rec.Code)
	}
	requestLink(a, h, "author@example.org", "192.0.2.1", "en")
	session := sessionToken(do(h, "POST", lastLink(t, m), "", nil))
	if rec := do(h, "GET", page, session, nil); rec.Code != http.StatusOK {
		t.Errorf("the reinstated author on their exercise: status %d, want 200", rec.Code)
	}

	// Without exercises, a revoked author can be deleted, sessions too.
	if err := exercises.Delete(ctx, a.db, ex); err != nil {
		t.Fatal(err)
	}
	do(h, "POST", aid+"/revoke", admin, nil)
	if rec := do(h, "POST", aid+"/delete", admin, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("delete: status %d", rec.Code)
	}
	var rows int
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM accounts WHERE id = ?)
		+ (SELECT count(*) FROM account_sessions WHERE account_id = ?)
		+ (SELECT count(*) FROM sign_in_links WHERE account_id = ?)`, id, id, id).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("after delete: %d rows of the account, err %v; want none", rows, err)
	}

	// An invitation can be revoked, and its link stops working (D200).
	do(h, "POST", "/admin/accounts", admin, url.Values{"email": {"typo@example.org"}})
	invitation := lastLink(t, m)
	body = do(h, "GET", "/admin/accounts", admin, nil).Body.String()
	var typo int64
	a.db.QueryRow("SELECT id FROM accounts WHERE email = 'typo@example.org'").Scan(&typo)
	tid := "/admin/accounts/" + strconv.FormatInt(typo, 10)
	if !strings.Contains(body, tid+"/revoke") {
		t.Error("an invited account has no Revoke")
	}
	do(h, "POST", tid+"/revoke", admin, nil)
	if rec := do(h, "GET", invitation, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a revoked invitation's link: status %d, want 404", rec.Code)
	}
	if rec := do(h, "POST", tid+"/delete", admin, nil); rec.Code != http.StatusSeeOther || accountStatus(t, a.db, "typo@example.org") != "" {
		t.Errorf("delete a revoked invitation: status %d", rec.Code)
	}
}

// TestAccountActionChecks checks who may act on which account (FR-ACC-14,
// NFR-SEC-06).
func TestAccountActionChecks(t *testing.T) {
	a, h, _ := newSignInApp(t)
	admin := adminToken(t, a.db)
	_, author := newAuthor(t, a.db, "author@example.org")
	tests := []struct {
		name, method, path, token string
		status                    int
	}{
		{"page, no session", "GET", "/admin/accounts", "", http.StatusForbidden},
		{"page, author", "GET", "/admin/accounts", author, http.StatusForbidden},
		{"invite, author", "POST", "/admin/accounts", author, http.StatusForbidden},
		{"revoke, author", "POST", "/admin/accounts/2/revoke", author, http.StatusForbidden},
		{"delete, author", "POST", "/admin/accounts/2/delete", author, http.StatusForbidden},
		{"revoke the admin", "POST", "/admin/accounts/1/revoke", admin, http.StatusForbidden},
		{"delete the admin", "POST", "/admin/accounts/1/delete", admin, http.StatusForbidden},
		{"resend to the admin", "POST", "/admin/accounts/1/resend", admin, http.StatusForbidden},
		{"reinstate an active author", "POST", "/admin/accounts/2/reinstate", admin, http.StatusForbidden},
		{"delete an active author", "POST", "/admin/accounts/2/delete", admin, http.StatusForbidden},
		{"unknown account", "POST", "/admin/accounts/99/revoke", admin, http.StatusNotFound},
		{"not an id", "POST", "/admin/accounts/x/revoke", admin, http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := do(h, tt.method, tt.path, tt.token, url.Values{"email": {"c@example.org"}}); rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
	}
	if accountStatus(t, a.db, "admin@example.org") != accounts.StatusActive ||
		accountStatus(t, a.db, "author@example.org") != accounts.StatusActive ||
		accountStatus(t, a.db, "c@example.org") != "" {
		t.Error("a refused action changed an account")
	}
}

// TestOwnership is T20's acceptance check: an author can't see or change
// another author's drafts, by UI or by URL (D20, NFR-SEC-06).
func TestOwnership(t *testing.T) {
	a, h, _ := newAuthorApp(t)
	ctx := context.Background()
	admin := adminToken(t, a.db)
	owner, _ := newAuthor(t, a.db, "owner@example.org")
	_, other := newAuthor(t, a.db, "other@example.org")
	ex, err := exercises.Create(ctx, a.db, owner, "Owner's draft", "Secret plans.", exercises.DefaultVoice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	seg, err := exercises.AddSegment(ctx, a.db, ex, "Hello there.", 50, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`UPDATE segments SET audio_status = ? WHERE id = ?`, exercises.Ready, seg); err != nil {
		t.Fatal(err)
	}
	e := exercisePath(ex)
	s := e + "/segments/" + strconv.FormatInt(seg, 10)
	public := "/exercises/" + strconv.FormatInt(ex, 10)

	// By UI: the other author's list doesn't show it.
	if body := do(h, "GET", "/author", other, nil).Body.String(); strings.Contains(body, "Owner&#39;s draft") || strings.Contains(body, e) {
		t.Error("My exercises shows another author's draft")
	}

	// By URL: every route on the exercise is "not found", and changes
	// nothing.
	routes := []struct{ method, path string }{
		{"GET", e},
		{"POST", e},
		{"POST", e + "/publish"},
		{"POST", e + "/unpublish"},
		{"POST", e + "/delete"},
		{"POST", e + "/segments"},
		{"POST", s},
		{"POST", s + "/move"},
		{"POST", s + "/delete"},
		{"POST", s + "/use-tts"},
		{"POST", s + "/retry-tts"},
		{"GET", s + "/status"},
		{"GET", public},
		{"POST", public + "/start"},
		{"GET", public + "/summary"},
	}
	form := url.Values{"title": {"Taken"}, "voice": {exercises.DefaultVoice}, "text": {"Changed."}, "dir": {"up"}}
	for _, r := range routes {
		for _, send := range []func(http.Handler, string, string, string, url.Values) *httptest.ResponseRecorder{do, htmx} {
			if rec := send(h, r.method, r.path, other, form); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s by another author: status %d, want 404", r.method, r.path, rec.Code)
			}
		}
	}
	if rec := record(h, s+"/recording", other, "take"); rec.Code != http.StatusNotFound {
		t.Errorf("recording by another author: status %d, want 404", rec.Code)
	}
	got, err := exercises.Get(ctx, a.db, ex)
	if err != nil {
		t.Fatal(err)
	}
	segs, err := exercises.Segments(ctx, a.db, ex)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Owner's draft" || got.Status != exercises.Draft || len(segs) != 1 ||
		segs[0].Text != "Hello there." || segs[0].Source != exercises.SourceTTS {
		t.Errorf("another author changed the draft: %+v, segments %+v", got, segs)
	}

	// The admin may (D20).
	if rec := do(h, "GET", e, admin, nil); rec.Code != http.StatusOK {
		t.Errorf("the admin on an author's draft: status %d, want 200", rec.Code)
	}
}
