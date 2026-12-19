package server

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dueForRenewal makes every session and learner due for renewal: last
// renewed two hours ago.
func dueForRenewal(t *testing.T, db *sql.DB) {
	t.Helper()
	past := time.Now().Add(-2 * time.Hour)
	if _, err := db.Exec(`UPDATE account_sessions SET expires_at = ?`, past.Add(defaultLifetime).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE learners SET last_active_at = ?`, past.Unix()); err != nil {
		t.Fatal(err)
	}
}

// renewals returns the stored session expiries and learner activity times,
// to tell whether a request renewed them.
func renewals(t *testing.T, db *sql.DB) string {
	t.Helper()
	var s string
	err := db.QueryRow(`SELECT (SELECT group_concat(expires_at) FROM account_sessions) || '/' ||
		(SELECT group_concat(last_active_at) FROM learners)`).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestCookieFreePaths checks that static files and reference audio, which
// caches keep, never carry a cookie: a session or learner due for renewal
// isn't renewed there, and an unknown one isn't cleared. A page renews
// both, and isn't stored.
func TestCookieFreePaths(t *testing.T) {
	a, h, _, admin := newPracticeApp(t)
	learner := startLearner(t, h, practiceExercise(t, a.db, true, "Hello there."))
	audio := strings.Repeat("ab", 16) + ".mp3"
	if err := os.WriteFile(filepath.Join(a.audioDir, audio), []byte("mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := &http.Cookie{Name: sessionCookie, Value: admin}
	unknown := []*http.Cookie{{Name: sessionCookie, Value: "unknown"}, {Name: learnerCookie, Value: "unknown"}}

	dueForRenewal(t, a.db)
	before := renewals(t, a.db)
	for _, path := range []string{"/static/app.css", "/robots.txt", "/audio/" + audio} {
		for _, cookies := range [][]*http.Cookie{{session, learner}, unknown} {
			rec := visit(h, http.MethodGet, path, cookies...)
			if rec.Code != http.StatusOK || len(rec.Result().Cookies()) > 0 {
				t.Errorf("GET %s with %s: status %d, cookies %v", path, cookies[0].Value, rec.Code, rec.Result().Cookies())
			}
		}
	}
	if after := renewals(t, a.db); after != before {
		t.Errorf("renewed on a cookie-free path: %s, then %s", before, after)
	}
	rec := visit(h, http.MethodGet, "/audio/"+audio, session, learner)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("audio: Cache-Control %q", got)
	}

	rec = visit(h, http.MethodGet, "/", session, learner)
	if len(rec.Result().Cookies()) != 2 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("page: cookies %v, Cache-Control %q; want both renewed, no-store",
			rec.Result().Cookies(), rec.Header().Get("Cache-Control"))
	}
	if after := renewals(t, a.db); after == before {
		t.Error("a page didn't renew the session and the learner")
	}
}

// TestPageCacheControl checks the Cache-Control of pages and of responses
// that set cookies.
func TestPageCacheControl(t *testing.T) {
	a, h, _, admin := newPracticeApp(t)
	learner := startLearner(t, h, practiceExercise(t, a.db, true, "Hello there."))
	session := &http.Cookie{Name: sessionCookie, Value: admin}
	for _, tt := range []struct {
		name string
		rec  *httptest.ResponseRecorder
		want string
	}{
		{"a visitor's page", visit(h, http.MethodGet, "/"), "private, no-cache"},
		{"a learner's page", visit(h, http.MethodGet, "/", learner), "private, no-cache"},
		{"an account's page", visit(h, http.MethodGet, "/", session), "no-store"},
		{"an account's error page", visit(h, http.MethodGet, "/nowhere", session), "no-store"},
		{"Start, which sets the learner cookie", visit(h, http.MethodPost, "/exercises/1/start"), "no-store"},
		{"the language switch", do(h, http.MethodPost, "/lang", "", url.Values{"lang": {"it"}, "return": {"/"}}), "no-store"},
		{"the theme switch", do(h, http.MethodPost, "/theme", "", url.Values{"theme": {"dark"}, "return": {"/"}}), "no-store"},
		{"sign-out", do(h, http.MethodPost, "/sign-out", admin, nil), "no-store"},
	} {
		if got := tt.rec.Header().Get("Cache-Control"); got != tt.want {
			t.Errorf("%s: status %d, Cache-Control %q, want %q", tt.name, tt.rec.Code, got, tt.want)
		}
	}
}
