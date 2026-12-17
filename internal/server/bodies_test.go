package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

// multipartBody returns a multipart form with one file of size bytes, and
// its content type.
func multipartBody(size int) ([]byte, string) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("audio", "recording")
	fw.Write(bytes.Repeat([]byte("a"), size))
	mw.Close()
	return body.Bytes(), mw.FormDataContentType()
}

// TestBodyLimits checks the limits of D188 on a form route: too large is
// 413, multipart is 415, malformed is 400, and nothing reaches the temp
// folder, also with a session cookie (the middleware copies the request).
func TestBodyLimits(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	_, h, admin := newAuthorApp(t)

	large := url.Values{"lang": {strings.Repeat("a", formMax)}}
	if rec := do(h, "POST", "/lang", admin, large); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("form over the limit: status %d, want 413", rec.Code)
	}
	body, contentType := multipartBody(40 << 20) // past Go's 32 MB in memory
	if rec := post(h, "/lang", admin, contentType, body, false); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("multipart form: status %d, want 415", rec.Code)
	}
	if rec := post(h, "/lang", admin, "application/x-www-form-urlencoded", []byte("lang=%zz"), false); rec.Code != http.StatusBadRequest {
		t.Errorf("malformed form: status %d, want 400", rec.Code)
	}
	if rec := do(h, "POST", "/lang", admin, url.Values{"lang": {"it"}, "return": {"/"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("form: status %d, want 303", rec.Code)
	}
	assertEmpty(t, tmp)
}

// TestUploadRoutes checks that every POST route of routes() but those in
// uploadRoutes refuses a multipart body, and that those take one (D188).
// The routes are read from server.go, so a new one is checked too. An
// upload route missing from the list is caught by its own test, which gets
// 415.
func TestUploadRoutes(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	patterns := regexp.MustCompile(`"(POST /[^"]*)"`).FindAllStringSubmatch(string(src), -1)
	if len(patterns) < 20 {
		t.Fatalf("found %d POST routes in server.go", len(patterns))
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	_, h, admin := newAuthorApp(t)
	wildcard := regexp.MustCompile(`\{[^}]*\}`)
	for _, m := range patterns {
		pattern := m[1]
		path := wildcard.ReplaceAllString(strings.TrimPrefix(pattern, "POST "), "1")
		body, contentType := multipartBody(1 << 10)
		rec := post(h, path, admin, contentType, body, true)
		if refused := rec.Code == http.StatusUnsupportedMediaType; refused == uploadRoutes[pattern] {
			t.Errorf("%s: status %d with a multipart body; upload route: %v", pattern, rec.Code, uploadRoutes[pattern])
		}
	}
	assertEmpty(t, tmp)
}

// TestUploadInMemory checks that an upload near the limit, with a session
// cookie, leaves nothing in the temp folder (D188).
func TestUploadInMemory(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	a, h, admin := newAuthorApp(t)
	body, contentType := multipartBody(int(a.settings.Get().Params.UploadMax()) - 1)
	if rec := post(h, "/admin/settings/stt/test", admin, contentType, body, true); rec.Code == http.StatusRequestEntityTooLarge || rec.Code == http.StatusUnsupportedMediaType {
		t.Errorf("upload: status %d", rec.Code)
	}
	assertEmpty(t, tmp)
}

// assertEmpty fails the test if dir has files.
func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("%s: %d files left", dir, len(left))
	}
}
