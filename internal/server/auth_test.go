package server

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// do sends a request to h, from the site itself, with the session cookie if
// token isn't empty, and form as the body of a POST.
func do(h http.Handler, method, path, token string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if token != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// sessionToken returns the session token a response sets, or "".
func sessionToken(rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

const setupInProgress = "<h1>Setup in progress</h1>"

// defaultLifetime is the session lifetime of a new app: a session created
// with it isn't renewed by the next request.
var defaultLifetime = settings.DefaultParams().SessionLifetime()

func TestSetup(t *testing.T) {
	db := newTestDB(t)
	var logs bytes.Buffer
	a, err := newApp(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	path := setupPath(a.setupSecret)
	if !strings.Contains(logs.String(), "path="+path) {
		t.Errorf("the log doesn't show the setup path %s:\n%s", path, logs.String())
	}

	// Before setup, every page shows "setup in progress" (FR-ACC-15), without
	// the language switch.
	for _, req := range []struct{ method, path string }{
		{"GET", "/"}, {"GET", "/missing"}, {"GET", "/admin/settings"}, {"POST", "/lang"}, {"POST", "/sign-out"},
	} {
		rec := do(h, req.method, req.path, "", url.Values{"lang": {"it"}, "return": {"/"}})
		body := rec.Body.String()
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, setupInProgress) {
			t.Errorf("%s %s before setup: status %d, want 503 and the setup page:\n%s", req.method, req.path, rec.Code, body)
		}
		if strings.Contains(body, `action="/lang"`) {
			t.Errorf("%s %s before setup: the page has the language switch", req.method, req.path)
		}
	}
	for _, p := range []string{"/health", "/static/app.css", "/robots.txt"} {
		if rec := do(h, "GET", p, "", nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s before setup: status %d, want 200", p, rec.Code)
		}
	}
	if rec := do(h, "GET", "/setup/wrong", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("wrong secret: status %d, want 404", rec.Code)
	}
	if rec := do(h, "GET", path, "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `name="email"`) {
		t.Errorf("GET %s: status %d, want 200 and the email form", path, rec.Code)
	}

	rec := do(h, "POST", path, "", url.Values{"email": {"Admin <admin@example.org>"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `aria-invalid="true"`) {
		t.Errorf("invalid email: status %d, want 400 and the form with an error", rec.Code)
	}

	rec = do(h, "POST", path, "", url.Values{"email": {"  Admin@Example.org "}})
	token := sessionToken(rec)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/settings" || token == "" {
		t.Fatalf("setup: status %d, Location %q, session %q; want 303 to /admin/settings with a session",
			rec.Code, rec.Header().Get("Location"), token)
	}
	var email, role, status string
	var lastSignIn sql.NullInt64
	if err := db.QueryRow("SELECT email, role, status, last_sign_in_at FROM accounts").
		Scan(&email, &role, &status, &lastSignIn); err != nil {
		t.Fatal(err)
	}
	if email != "Admin@Example.org" || role != "admin" || status != "active" || !lastSignIn.Valid {
		t.Errorf("account: %q %s %s, last sign-in %v; want Admin@Example.org admin active, signed in",
			email, role, status, lastSignIn)
	}

	// After setup the setup URL is a 404, and the site works (FR-ACC-18).
	if rec := do(h, "GET", path, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET %s after setup: status %d, want 404", path, rec.Code)
	}
	if rec := do(h, "POST", path, "", url.Values{"email": {"other@example.org"}}); rec.Code != http.StatusNotFound {
		t.Errorf("POST %s after setup: status %d, want 404", path, rec.Code)
	}
	if rec := do(h, "GET", "/", "", nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), setupInProgress) {
		t.Errorf("GET / after setup: status %d, want 200 and the home page", rec.Code)
	}
	if rec := do(h, "GET", "/admin/settings", token, nil); rec.Code != http.StatusOK {
		t.Errorf("GET /admin/settings as the new admin: status %d, want 200", rec.Code)
	}

	// A restart finds setup finished: no setup path.
	logs.Reset()
	a, err = newApp(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if !a.setupDone.Load() || strings.Contains(logs.String(), "/setup/") {
		t.Errorf("restart after setup: setup done %v, log:\n%s", a.setupDone.Load(), logs.String())
	}
}

// TestSetupSecretPerStart: every start before setup has a new secret, and
// only the newest works (FR-ACC-16).
func TestSetupSecretPerStart(t *testing.T) {
	db := newTestDB(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	first, err := newApp(context.Background(), logger, db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	second, err := newApp(context.Background(), logger, db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(second.setupSecret) < 26 || first.setupSecret == second.setupSecret {
		t.Fatalf("secrets %q and %q: want two different ones of 26 characters", first.setupSecret, second.setupSecret)
	}
	if rec := do(second.routes(), "GET", setupPath(first.setupSecret), "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("the previous start's setup path: status %d, want 404", rec.Code)
	}
}

func TestRoleChecks(t *testing.T) {
	h, db := newHandlerDB(t)
	ctx := context.Background()
	now := time.Now()
	session := func(email, status string) string {
		var id int64 = 1 // the admin
		if email != "" {
			res, err := db.Exec("INSERT INTO accounts (email, role, status, created_at) VALUES (?, 'author', ?, ?)",
				email, status, now.Unix())
			if err != nil {
				t.Fatal(err)
			}
			id, _ = res.LastInsertId()
		}
		token, err := accounts.NewSession(ctx, db, id, now, defaultLifetime)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	admin := session("", "")
	author := session("author@example.org", "active")
	revoked := session("revoked@example.org", "revoked")

	tests := []struct {
		name, method, path, token string
		status                    int
	}{
		{"admin page, no session", "GET", "/admin/settings", "", http.StatusForbidden},
		{"admin page, unknown token", "GET", "/admin/settings", "nope", http.StatusForbidden},
		{"admin page, author", "GET", "/admin/settings", author, http.StatusForbidden},
		{"admin page, revoked author", "GET", "/admin/settings", revoked, http.StatusForbidden},
		{"admin page, admin", "GET", "/admin/settings", admin, http.StatusOK},
		{"sign out, no session", "POST", "/sign-out", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		if rec := do(h, tt.method, tt.path, tt.token, nil); rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
	}

	// The header: "Admin" only for the admin, "Sign out" for both.
	for _, tt := range []struct {
		name, token    string
		admin, signOut bool
	}{
		{"no session", "", false, false},
		{"author", author, false, true},
		{"admin", admin, true, true},
	} {
		body := do(h, "GET", "/", tt.token, nil).Body.String()
		if got := strings.Contains(body, `href="/admin/settings"`); got != tt.admin {
			t.Errorf("header, %s: Admin link %v, want %v", tt.name, got, tt.admin)
		}
		if got := strings.Contains(body, `action="/sign-out"`); got != tt.signOut {
			t.Errorf("header, %s: Sign out %v, want %v", tt.name, got, tt.signOut)
		}
	}

	// A cookie with no valid session is cleared.
	rec := do(h, "GET", "/", revoked, nil)
	if c := rec.Header().Get("Set-Cookie"); !strings.HasPrefix(c, "session=;") || !strings.Contains(c, "Max-Age=0") {
		t.Errorf("revoked session: Set-Cookie %q, want the cookie cleared", c)
	}
}

func TestSignOut(t *testing.T) {
	h, db := newHandlerDB(t)
	token, err := accounts.NewSession(context.Background(), db, 1, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, "POST", "/sign-out", token, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Errorf("sign out: status %d, Location %q; want 303 to /", rec.Code, rec.Header().Get("Location"))
	}
	if c := rec.Header().Get("Set-Cookie"); !strings.HasPrefix(c, "session=;") || !strings.Contains(c, "Max-Age=0") {
		t.Errorf("sign out: Set-Cookie %q, want the cookie cleared", c)
	}
	if rec := do(h, "GET", "/admin/settings", token, nil); rec.Code != http.StatusForbidden {
		t.Errorf("admin page after sign-out with the old token: status %d, want 403", rec.Code)
	}
}

func TestSessionCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	setSessionCookie(rec, "TOKEN", 30*24*time.Hour)
	want := "session=TOKEN; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax"
	if got := rec.Header().Get("Set-Cookie"); got != want {
		t.Errorf("Set-Cookie %q, want %q", got, want)
	}
}
