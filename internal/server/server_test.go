package server

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/i18n"
	"github.com/duddo/speech-shadowing/internal/web"
)

// newHandler returns the handler of an app whose setup is finished.
func newHandler(t *testing.T) http.Handler {
	t.Helper()
	h, _ := newHandlerDB(t)
	return h
}

// newHandlerDB returns the handler of an app whose setup is finished, and
// its database. The admin is account 1.
func newHandlerDB(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db := newTestDB(t)
	if _, err := accounts.CreateAdmin(context.Background(), db, "admin@example.org", time.Now()); err != nil {
		t.Fatal(err)
	}
	h, err := Handler(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)), db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return h, db
}

// newDataDir returns a temporary data directory with its folders.
func newDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := prepareDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// newTestDB returns a new, migrated database in a temporary directory.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, _, err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRoutes(t *testing.T) {
	h := newHandler(t)
	tests := []struct {
		path        string
		status      int
		contentType string
	}{
		{"/", http.StatusOK, "text/html; charset=utf-8"},
		{"/health", http.StatusOK, "text/plain; charset=utf-8"},
		{"/static/htmx.min.js", http.StatusOK, "text/javascript; charset=utf-8"},
		{"/static/app.css", http.StatusOK, "text/css; charset=utf-8"},
		{"/static/fonts/atkinson-hyperlegible-400-latin.woff2", http.StatusOK, "font/woff2"},
		{"/static/logo.svg", http.StatusOK, "image/svg+xml"},
		{"/static/favicon-32.png", http.StatusOK, "image/png"},
		{"/static/apple-touch-icon.png", http.StatusOK, "image/png"},
		{"/robots.txt", http.StatusOK, "text/plain; charset=utf-8"},
		{"/static/", http.StatusNotFound, ""},
		{"/missing", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.status {
			t.Errorf("GET %s: status %d, want %d", tt.path, rec.Code, tt.status)
		}
		if tt.contentType != "" && rec.Header().Get("Content-Type") != tt.contentType {
			t.Errorf("GET %s: Content-Type %q, want %q", tt.path, rec.Header().Get("Content-Type"), tt.contentType)
		}
	}
}

func TestHealthDatabaseDown(t *testing.T) {
	h, db := newHandlerDB(t)
	db.Close()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /health with the database closed: status %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestPrepareDataDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"tmp/rec.webm", "tmp/job/part.wav", "audio/ref.mp3"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareDataDir(dir); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "tmp")); err != nil || len(entries) > 0 {
		t.Errorf("tmp after start: %d entries, err %v; want empty", len(entries), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "audio/ref.mp3")); err != nil {
		t.Errorf("audio file gone: %v", err)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newHandler(t)
	for _, path := range []string{"/", "/missing", "/static/app.css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		for name, want := range map[string]string{
			"Content-Security-Policy":   contentSecurityPolicy,
			"Referrer-Policy":           "same-origin",
			"X-Content-Type-Options":    "nosniff",
			"X-Frame-Options":           "DENY",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, want)
			}
		}
	}
}

func TestCheckOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := checkOrigin(ok)
	tests := []struct {
		name    string
		method  string
		headers map[string]string
		status  int
		host    string // example.com if ""
	}{
		{"GET needs no check", http.MethodGet, nil, http.StatusOK, ""},
		{"POST without headers", http.MethodPost, nil, http.StatusForbidden, ""},
		{"Sec-Fetch-Site same-origin", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK, ""},
		{"Sec-Fetch-Site same-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden, ""},
		{"Sec-Fetch-Site cross-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden, ""},
		{"Origin equals Host", http.MethodPost, map[string]string{"Origin": "https://example.com"}, http.StatusOK, ""},
		{"Origin of another host", http.MethodPost, map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden, ""},
		{"Origin with another port", http.MethodPost, map[string]string{"Origin": "https://example.com:8443"}, http.StatusForbidden, ""},
		{"Origin null", http.MethodPost, map[string]string{"Origin": "null"}, http.StatusForbidden, ""},
		// D189: the browser's verdict decides; Origin must be HTTPS.
		{"same-site with a matching Origin", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://example.com"}, http.StatusForbidden, ""},
		{"same-site from plain HTTP", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://example.com"}, http.StatusForbidden, ""},
		{"Origin over plain HTTP", http.MethodPost, map[string]string{"Origin": "http://example.com"}, http.StatusForbidden, ""},
		{"Origin with a path", http.MethodPost, map[string]string{"Origin": "https://example.com/"}, http.StatusForbidden, ""},
		{"localhost over HTTP", http.MethodPost, map[string]string{"Origin": "http://localhost:8080"}, http.StatusOK, "localhost:8080"},
		{"127.0.0.1 over HTTP", http.MethodPost, map[string]string{"Origin": "http://127.0.0.1:8080"}, http.StatusOK, "127.0.0.1:8080"},
		{"[::1] over HTTP", http.MethodPost, map[string]string{"Origin": "http://[::1]:8080"}, http.StatusOK, "[::1]:8080"},
		{"localhost over HTTPS", http.MethodPost, map[string]string{"Origin": "https://localhost:8080"}, http.StatusOK, "localhost:8080"},
		{"localhost, Origin of another port", http.MethodPost, map[string]string{"Origin": "http://localhost:9999"}, http.StatusForbidden, "localhost:8080"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(tt.method, "https://example.com/lang", strings.NewReader(""))
		if tt.host != "" {
			r.Host = tt.host
		}
		for k, v := range tt.headers {
			r.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
	}
}

func TestRedactPath(t *testing.T) {
	tests := map[string]string{
		"/":                    "/",
		"/exercises/3":         "/exercises/3",
		"/auth/s3cret":         "/auth/***",
		"/auth//s3cret":        "/auth/***",
		"/setup/s3cret":        "/setup/***",
		"/setup/s3cret/extra":  "/setup/***/extra",
		"/authors/not-a-token": "/authors/not-a-token",
	}
	for in, want := range tests {
		if got := redactPath(in); got != want {
			t.Errorf("redactPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// homeIntro returns the home page's intro in the given language, as the
// page shows it.
func homeIntro(t *testing.T, code string) string {
	t.Helper()
	catalog, err := i18n.Load(web.I18n)
	if err != nil {
		t.Fatal(err)
	}
	lang, _ := catalog.Lookup(code)
	text, err := lang.T("home.intro")
	if err != nil {
		t.Fatal(err)
	}
	return template.HTMLEscapeString(text)
}

func TestPageLanguage(t *testing.T) {
	h := newHandler(t)
	tests := []struct {
		name           string
		acceptLanguage string
		cookie         string
		want           string
	}{
		{"no preference", "", "", "en"},
		{"browser prefers Italian", "it-IT,it;q=0.9,en;q=0.8", "", "it"},
		{"browser prefers English", "en-GB,en;q=0.9,it;q=0.8", "", "en"},
		{"cookie wins over the browser", "it-IT,it;q=0.9", "en", "en"},
		{"unknown cookie value ignored", "it-IT,it;q=0.9", "fr", "it"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", tt.acceptLanguage)
		if tt.cookie != "" {
			r.AddCookie(&http.Cookie{Name: "lang", Value: tt.cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		body := rec.Body.String()
		if !strings.Contains(body, `<html lang="`+tt.want+`">`) || !strings.Contains(body, homeIntro(t, tt.want)) {
			t.Errorf("%s: home page not in %q:\n%s", tt.name, tt.want, body)
		}
		if c := rec.Header().Get("Set-Cookie"); c != "" {
			t.Errorf("%s: GET / sets a cookie: %s", tt.name, c)
		}
	}
}

func TestNegotiate(t *testing.T) {
	catalog, err := i18n.Load(web.I18n)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"":                                 "en",
		"it":                               "it",
		"it-IT,it;q=0.9,en-US;q=0.8":       "it",
		"en-US,en;q=0.9,it;q=0.8":          "en",
		"fr-FR,fr;q=0.9,it;q=0.8,en;q=0.7": "it", // Italian before English
		"fr-FR,fr;q=0.9,en;q=0.8,it;q=0.7": "en",
		"de":                               "en", // neither: English
		"en;q=0.5,it;q=0.9":                "it", // by q, not by position
		"it;q=0,en":                        "en", // q=0: not Italian
		"IT-it":                            "it",
		"it;q=x":                           "en", // malformed entry skipped
	}
	for header, want := range tests {
		if got := negotiate(catalog, header).Code; got != want {
			t.Errorf("negotiate(%q) = %s, want %s", header, got, want)
		}
	}
}

func TestLanguageSwitch(t *testing.T) {
	h := newHandler(t)
	post := func(form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/lang", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	rec := post(url.Values{"lang": {"it"}, "return": {"/exercises/3?q=a"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/exercises/3?q=a" {
		t.Errorf("switch: status %d, Location %q; want 303 back to /exercises/3?q=a", rec.Code, rec.Header().Get("Location"))
	}
	// 12 months, the default (D141).
	want := fmt.Sprintf("lang=it; Path=/; Max-Age=%d; HttpOnly; Secure; SameSite=Lax", monthsInSeconds(time.Now(), 12))
	if got := rec.Header().Get("Set-Cookie"); got != want {
		t.Errorf("switch: Set-Cookie %q, want %q", got, want)
	}

	rec = post(url.Values{"lang": {"fr"}, "return": {"/"}})
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("unknown language: status %d, Set-Cookie %q; want 400 and no cookie", rec.Code, rec.Header().Get("Set-Cookie"))
	}

	// On every page twice: in the header row, and in the phone menu (D203).
	body := do(h, http.MethodGet, "/", "", nil).Body.String()
	menu := body[strings.Index(body, `class="nav-menu"`):]
	if strings.Count(body, `action="/lang"`) != 2 || !strings.Contains(menu, `action="/lang"`) {
		t.Error("the language switch should be in the header row and in the phone menu")
	}
}

func TestThemeSwitch(t *testing.T) {
	h := newHandler(t)
	post := func(form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/theme", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	rec := post(url.Values{"theme": {"dark"}, "return": {"/sign-in"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/sign-in" {
		t.Errorf("switch: status %d, Location %q; want 303 back to /sign-in", rec.Code, rec.Header().Get("Location"))
	}
	// As long as the language cookie (D184).
	want := fmt.Sprintf("theme=dark; Path=/; Max-Age=%d; HttpOnly; Secure; SameSite=Lax", monthsInSeconds(time.Now(), 12))
	if got := rec.Header().Get("Set-Cookie"); got != want {
		t.Errorf("switch: Set-Cookie %q, want %q", got, want)
	}
	if rec = post(url.Values{"theme": {"blue"}, "return": {"/"}}); rec.Code != http.StatusBadRequest || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("unknown theme: status %d, Set-Cookie %q; want 400 and no cookie", rec.Code, rec.Header().Get("Set-Cookie"))
	}

	// The page carries the chosen theme; without the cookie, none.
	page := func(cookie string) string {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: themeCookie, Value: cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Body.String()
	}
	if body := page("dark"); !strings.Contains(body, `data-theme="dark"`) {
		t.Error("the page doesn't carry the theme of the cookie")
	}
	for _, cookie := range []string{"", "blue"} {
		if strings.Contains(page(cookie), "data-theme") {
			t.Errorf("cookie %q: the page carries a theme, want none", cookie)
		}
	}
}

func TestLocalPath(t *testing.T) {
	tests := map[string]string{
		"/":                    "/",
		"/exercises/3?q=a b":   "/exercises/3?q=a b",
		"":                     "/",
		"exercises":            "/",
		"https://evil.example": "/",
		"//evil.example":       "/",
		"/\\evil.example":      "/",
		"/\t/evil.example":     "/",
	}
	for in, want := range tests {
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestStaticVersions checks the versioned static URLs (D197): the page
// links the current version, which is kept for a year; another URL is
// checked each time, and its ETag gives a 304.
func TestStaticVersions(t *testing.T) {
	h := newHandler(t)
	v := staticVersions["app.css"]
	url := "/static/app.css?v=" + v
	if body := visit(h, http.MethodGet, "/").Body.String(); !strings.Contains(body, `href="`+url+`"`) {
		t.Fatalf("the page doesn't link %s:\n%s", url, body)
	}
	for _, tt := range []struct{ path, cache string }{
		{url, "public, max-age=31536000, immutable"},
		{"/static/app.css", "no-cache"},
		{"/static/app.css?v=old", "no-cache"},
	} {
		rec := visit(h, http.MethodGet, tt.path)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != tt.cache || rec.Header().Get("ETag") != `"`+v+`"` {
			t.Errorf("GET %s: status %d, Cache-Control %q, ETag %q; want 200, %q, %q", tt.path, rec.Code,
				rec.Header().Get("Cache-Control"), rec.Header().Get("ETag"), tt.cache, `"`+v+`"`)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/static/app.css", nil)
	r.Header.Set("If-None-Match", `"`+v+`"`)
	if rec := send(h, r); rec.Code != http.StatusNotModified {
		t.Errorf("GET with the current ETag: status %d, want 304", rec.Code)
	}
	if _, err := staticURL("missing.css"); err == nil {
		t.Error("static of a missing file: no error")
	}
}
