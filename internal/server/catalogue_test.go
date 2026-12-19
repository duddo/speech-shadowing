package server

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/exercises"
)

// visit sends a request from the site itself, as a browser with the given
// cookies.
func visit(h http.Handler, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// newExercise creates an exercise of the admin, account 1, with one
// segment whose audio is ready; published if publish is true.
func newExercise(t *testing.T, db *sql.DB, title string, publish bool) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := exercises.Create(ctx, db, 1, title, "A description.", exercises.DefaultVoice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exercises.AddSegment(ctx, db, id, "Hello there.", 50, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE segments SET audio_status = ? WHERE exercise_id = ?`, exercises.Ready, id); err != nil {
		t.Fatal(err)
	}
	if publish {
		if err := exercises.Publish(ctx, db, id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// TestStart follows T15's acceptance criteria: no cookie is set before
// Start, and a shared exercise link works for a new visitor (FR-LRN-01, 02;
// D46).
func TestStart(t *testing.T) {
	a, h, _ := newAdminApp(t)
	id := newExercise(t, a.db, "At the airport", true)
	page := "/exercises/" + strconv.FormatInt(id, 10)

	// A new visitor browses: the catalogue, a search, the shared link. No
	// cookie.
	for _, path := range []string{"/", "/?q=airport", page} {
		rec := visit(h, http.MethodGet, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "At the airport") {
			t.Fatalf("GET %s: status %d, want 200 with the exercise:\n%s", path, rec.Code, rec.Body)
		}
		if c := rec.Header().Values("Set-Cookie"); len(c) > 0 {
			t.Errorf("GET %s sets a cookie before Start: %v", path, c)
		}
	}
	body := visit(h, http.MethodGet, page).Body.String()
	for _, want := range []string{`action="` + page + `/start"`, "Start exercise", "using a cookie", `href="/about"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the exercise page for a new visitor lacks %q", want)
		}
	}

	// Start creates the learner and opens the first segment.
	rec := visit(h, http.MethodPost, page+"/start")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page+"/segments/1" {
		t.Fatalf("Start: status %d to %q, want 303 to segment 1", rec.Code, rec.Header().Get("Location"))
	}
	cookie := learnerCookieOf(t, rec)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge < 360*24*3600 {
		t.Errorf("learner cookie %+v: want HttpOnly, Secure, SameSite=Lax, 12 months (FR-LRN-03, 04)", cookie)
	}
	var nickname string
	if err := a.db.QueryRow(`SELECT nickname FROM learners`).Scan(&nickname); err != nil {
		t.Fatal(err)
	}

	// With the cookie: My progress, with the nickname, in the header (D201),
	// no cookie line, and
	// Start creates no other learner.
	body = visit(h, http.MethodGet, page, cookie).Body.String()
	if !strings.Contains(body, `href="/me"`) || !strings.Contains(body, nickname+`</span> <small>My progress</small>`) ||
		strings.Contains(body, "using a cookie") {
		t.Errorf("the exercise page for learner %s: want My progress and no cookie line:\n%s", nickname, body)
	}
	if rec := visit(h, http.MethodPost, page+"/start", cookie); rec.Code != http.StatusSeeOther {
		t.Errorf("Start again: status %d, want 303", rec.Code)
	}
	var n int
	if err := a.db.QueryRow(`SELECT count(*) FROM learners`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d learners after two Starts, want 1 (%v)", n, err)
	}
}

// TestUnknownLearnerToken checks that an unknown token is no token: the
// cookie is cleared, and the page shows no error (FR-LRN-05).
func TestUnknownLearnerToken(t *testing.T) {
	_, h, _ := newAdminApp(t)
	rec := visit(h, http.MethodGet, "/", &http.Cookie{Name: learnerCookie, Value: "unknown"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if c := learnerCookieOf(t, rec); c.MaxAge >= 0 {
		t.Errorf("learner cookie %+v, want it cleared", c)
	}
}

// TestDraftPreview checks that a draft is "not found" for anyone but its
// author and the admin, who see it as a preview (D49, D130).
func TestDraftPreview(t *testing.T) {
	a, h, admin := newAdminApp(t)
	id := newExercise(t, a.db, "Draft", false)
	page := "/exercises/" + strconv.FormatInt(id, 10)
	session := &http.Cookie{Name: sessionCookie, Value: admin}

	for _, rec := range []*httptest.ResponseRecorder{
		visit(h, http.MethodGet, page),
		visit(h, http.MethodPost, page+"/start"),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("a draft for a visitor: status %d, want 404", rec.Code)
		}
	}
	if body := visit(h, http.MethodGet, "/").Body.String(); strings.Contains(body, page) {
		t.Error("the catalogue lists a draft")
	}
	if rec := visit(h, http.MethodGet, page, session); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Preview") {
		t.Errorf("a draft for the admin: status %d, want 200 with Preview", rec.Code)
	}
	if rec := visit(h, http.MethodPost, page+"/start", session); rec.Code != http.StatusSeeOther {
		t.Errorf("Start on a draft for the admin: status %d, want 303", rec.Code)
	}
}

// TestCatalogueSearch checks the search: with htmx only the list comes
// back, and the empty states differ (FR-CAT-05, 06).
func TestCatalogueSearch(t *testing.T) {
	a, h, _ := newAdminApp(t)
	if body := visit(h, http.MethodGet, "/").Body.String(); !strings.Contains(body, "no exercises yet") {
		t.Errorf("an empty catalogue: want the no-exercises message:\n%s", body)
	}
	newExercise(t, a.db, "Perché no", true)
	newExercise(t, a.db, "At the airport", true)

	r := httptest.NewRequest(http.MethodGet, "/?q=PERCHE", nil)
	r.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	body := rec.Body.String()
	if !strings.HasPrefix(strings.TrimSpace(body), `<div id="catalogue">`) ||
		!strings.Contains(body, "Perché no") || strings.Contains(body, "At the airport") {
		t.Errorf("htmx search: want only the list, with the one match:\n%s", body)
	}
	if body := visit(h, http.MethodGet, "/?q=zzz").Body.String(); !strings.Contains(body, "No exercise matches") {
		t.Errorf("no match: want the no-match message:\n%s", body)
	}
}

func TestPercent(t *testing.T) {
	a, _, _ := newAdminApp(t)
	for _, tt := range []struct {
		score float64
		want  percent
	}{
		{0, percent{0, "red"}},
		{0.339, percent{33, "red"}},
		{0.34, percent{34, "yellow"}},
		{0.57, percent{57, "yellow"}}, // 0.57 × 100 = 56.99999…
		{0.6699, percent{66, "yellow"}},
		{0.67, percent{67, "green"}},
		{0.999, percent{99, "green"}}, // rounded down: 100 only when perfect (D109)
		{1, percent{100, "green"}},
	} {
		if got := a.percent(tt.score); got != tt.want {
			t.Errorf("percent(%v) = %+v, want %+v", tt.score, got, tt.want)
		}
	}
}

// learnerCookieOf returns the learner cookie a response sets.
func learnerCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == learnerCookie {
			return c
		}
	}
	t.Fatalf("no learner cookie set")
	return nil
}
