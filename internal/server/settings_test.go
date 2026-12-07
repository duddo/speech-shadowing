package server

import (
	"context"
	"fmt"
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

// newAdminApp returns an app whose setup is finished, its handler and the
// admin's session token.
func newAdminApp(t *testing.T) (*app, http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	db := newTestDB(t)
	id, err := accounts.CreateAdmin(ctx, db, "admin@example.org", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), db, newDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	token, err := accounts.NewSession(ctx, db, id, time.Now(), defaultLifetime)
	if err != nil {
		t.Fatal(err)
	}
	return a, a.routes(), token
}

// paramsForm returns the parameters form with every default, changed by
// the given key, value pairs.
func paramsForm(changes ...string) url.Values {
	form := url.Values{}
	for _, p := range settings.ParamList {
		form.Set(p.Key, settings.FormatNumber(p.Default))
	}
	for i := 0; i < len(changes); i += 2 {
		form.Set(changes[i], changes[i+1])
	}
	return form
}

func TestSettingsPage(t *testing.T) {
	_, h, admin := newAdminApp(t)
	// The page shows one group at a time (D183): the first by default.
	rec := do(h, "GET", "/admin/settings", admin, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/settings: status %d", rec.Code)
	}
	if first := rec.Body.String(); !strings.Contains(first, `action="/admin/settings/general"`) ||
		strings.Contains(first, `action="/admin/settings/smtp"`) {
		t.Error("the page without ?group= doesn't show the general group alone")
	}
	var body string
	for _, group := range settingsGroups {
		rec := do(h, "GET", "/admin/settings?group="+group, admin, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /admin/settings?group=%s: status %d", group, rec.Code)
		}
		body += rec.Body.String()
	}
	for _, want := range []string{
		`action="/admin/settings/general"`, `action="/admin/settings/smtp"`, `action="/admin/settings/stt"`,
		`action="/admin/settings/tts"`, `action="/admin/settings/parameters"`,
		`name="en-US-m.voice_id"`, `name="upload_max_mb" value="5"`,
		`<legend>Practice and scores</legend>`, `<legend>Engines and queues</legend>`, // D183
		`class="banner"`,                 // email isn't ready (FR-ACC-19)
		"Save the email settings first.", // no test button yet
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the settings page lacks %s", want)
		}
	}
	if paramGroups[settings.ParamList[0].Key] == "" {
		t.Error("the first parameter doesn't start a named block")
	}
	if strings.Contains(do(h, "GET", "/", admin, nil).Body.String(), `class="banner"`) {
		t.Error("the banner shows on a page that isn't an admin page")
	}
}

// TestParameterTakesEffect is T10's acceptance check: a parameter changed
// in the panel applies at once, without a restart.
func TestParameterTakesEffect(t *testing.T) {
	_, h, admin := newAdminApp(t)
	rec := do(h, "POST", "/admin/settings/parameters", admin, paramsForm("lang_cookie_months", "1", "session_lifetime_days", "7"))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/settings?group=parameters&saved=parameters" {
		t.Fatalf("save: status %d, Location %q; want 303 back to the page", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(h, "POST", "/lang", "", url.Values{"lang": {"it"}, "return": {"/"}})
	want := fmt.Sprintf("Max-Age=%d;", monthsInSeconds(time.Now(), 1))
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, want) {
		t.Errorf("language cookie after the change: %q, want %s", c, want)
	}
	// The admin's 30-day session is shortened to 7 days on its next use.
	rec = do(h, "GET", "/admin/settings?group=parameters", admin, nil)
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Max-Age=604800;") {
		t.Errorf("session cookie after the change: %q, want Max-Age=604800 (7 days)", c)
	}
	if !strings.Contains(rec.Body.String(), `name="session_lifetime_days" value="7"`) {
		t.Error("the page doesn't show the new value")
	}
}

func TestSaveSettingsInvalid(t *testing.T) {
	a, h, admin := newAdminApp(t)
	tests := []struct {
		group string
		form  url.Values
		field string
	}{
		{"general", url.Values{"public_url": {"https://example.org/app"}}, "public_url"},
		{"general", url.Values{"public_url": {"ftp://example.org"}}, "public_url"},
		{"smtp", url.Values{"smtp_host": {"smtp.example.org"}, "smtp_port": {"0"}, "smtp_sender": {"x@example.org"}}, "smtp_port"},
		{"smtp", url.Values{"smtp_host": {"smtp.example.org"}, "smtp_port": {"587"}, "smtp_sender": {"nobody"}}, "smtp_sender"},
		{"stt", url.Values{"stt_endpoint": {"stt:8000"}}, "stt_endpoint"},
		{"tts", url.Values{"en-GB-m.endpoint": {"tts"}}, "en-GB-m.endpoint"},
		{"parameters", paramsForm("segments_max", "500"), "segments_max"},
	}
	for _, tt := range tests {
		rec := do(h, "POST", "/admin/settings/"+tt.group, admin, tt.form)
		body := rec.Body.String()
		if rec.Code != http.StatusBadRequest || !strings.Contains(body, `aria-describedby="err-`+tt.field+`"`) {
			t.Errorf("%s %v: status %d, want 400 with an error on %s", tt.group, tt.form, rec.Code, tt.field)
		}
		// What was entered is shown again.
		if v := tt.form.Get(tt.field); !strings.Contains(body, `value="`+v+`"`) {
			t.Errorf("%s: the page doesn't show %q again", tt.group, v)
		}
	}
	if s := a.settings.Get(); s.General.PublicURL != "" || s.SMTP.Configured() || s.Params.SegmentsMax() != 50 {
		t.Errorf("invalid input was saved: %+v", s)
	}
	if rec := do(h, "POST", "/admin/settings/other", admin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown group: status %d, want 404", rec.Code)
	}
}

func TestSaveSMTP(t *testing.T) {
	a, h, admin := newAdminApp(t)
	form := url.Values{
		"smtp_host": {"smtp.example.org"}, "smtp_port": {"465"}, "smtp_security": {"tls"},
		"smtp_user": {"user"}, "smtp_password": {"s3cret"}, "smtp_sender": {"no-reply@example.org"},
	}
	if rec := do(h, "POST", "/admin/settings/smtp", admin, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("save: status %d, want 303", rec.Code)
	}
	body := do(h, "GET", "/admin/settings", admin, nil).Body.String()
	if strings.Contains(body, "s3cret") {
		t.Error("the page shows the stored password (S14)")
	}
	// An empty password keeps the stored one (S14).
	form.Set("smtp_password", "")
	form.Set("smtp_port", "587")
	if rec := do(h, "POST", "/admin/settings/smtp", admin, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("save again: status %d, want 303", rec.Code)
	}
	if m := a.settings.Get().SMTP; m.Password != "s3cret" || m.Port != 587 || m.Security != settings.SecurityTLS {
		t.Errorf("SMTP after the second save: %+v; want the password kept", m)
	}
}

func TestTestEmail(t *testing.T) {
	a, h, admin := newAdminApp(t)
	ctx := context.Background()
	// A server that refuses the connection: port 1 on this machine.
	if err := a.settings.SaveSMTP(ctx, settings.SMTP{Host: "127.0.0.1", Port: 1, Security: settings.SecurityTLS, Sender: "no-reply@example.org"}); err != nil {
		t.Fatal(err)
	}
	if body := do(h, "GET", "/admin/settings?group=smtp", admin, nil).Body.String(); !strings.Contains(body, "Save the public URL first") ||
		strings.Contains(body, `action="/admin/settings/smtp/test"`) {
		t.Error("without a public URL the page offers the test email")
	}
	if err := a.settings.SaveGeneral(ctx, settings.General{PublicURL: "https://shadowing.example.org"}); err != nil {
		t.Fatal(err)
	}
	if body := do(h, "GET", "/admin/settings?group=smtp", admin, nil).Body.String(); !strings.Contains(body, `action="/admin/settings/smtp/test"`) {
		t.Error("with SMTP and the public URL the page doesn't offer the test email")
	}

	// Without htmx: back to the page, with a generic message.
	rec := do(h, "POST", "/admin/settings/smtp/test", admin, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/settings?group=smtp&test=failed" {
		t.Errorf("failed test: status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	// With htmx: the reason, in place.
	r := httptest.NewRequest("POST", "/admin/settings/smtp/test", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("HX-Request", "true")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: admin})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `<div id="smtp-test">`) ||
		!strings.Contains(body, "connection:") || strings.Contains(body, "<html") {
		t.Errorf("failed test with htmx: status %d, body:\n%s", rec.Code, body)
	}
	if a.settings.Get().SMTPTested {
		t.Error("a failed test marked the settings as tested")
	}
}
