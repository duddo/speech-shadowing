package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// mailbox collects the emails an app sends.
type mailbox struct {
	mu   sync.Mutex
	sent []email.Message
}

func (m *mailbox) send(_ context.Context, _ email.Server, msg email.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// newSignInApp returns an app with an admin and email ready, its handler
// and its mailbox.
func newSignInApp(t *testing.T) (*app, http.Handler, *mailbox) {
	t.Helper()
	a, h, _ := newAdminApp(t)
	ctx := context.Background()
	smtp := settings.SMTP{Host: "smtp.example.org", Port: 587, Security: settings.SecuritySTARTTLS, Sender: "no-reply@example.org"}
	for _, err := range []error{
		a.settings.SaveGeneral(ctx, settings.General{PublicURL: "https://shadowing.example.org"}),
		a.settings.SaveSMTP(ctx, smtp),
		a.settings.SetSMTPTested(ctx, smtp),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	m := &mailbox{}
	a.sendEmail = m.send
	a.sleep = func(time.Duration) {} // TestSignInTiming checks the wait
	return a, h, m
}

// requestLink posts the sign-in form from an IP address, in a language,
// and waits for the email to be sent.
func requestLink(a *app, h http.Handler, addr, ip, lang string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/sign-in", strings.NewReader(url.Values{"email": {addr}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("CF-Connecting-IP", ip)
	r.Header.Set("Accept-Language", lang)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	a.background.Wait()
	return rec
}

var linkPath = regexp.MustCompile(`(?m)^https://shadowing\.example\.org(/auth/\w+)\r?$`)

// TestSignIn is T11's acceptance check: a link works once, within its
// validity, in any browser; loading the link page alone doesn't use it.
func TestSignIn(t *testing.T) {
	a, h, m := newSignInApp(t)
	if body := do(h, "GET", "/", "", nil).Body.String(); !strings.Contains(body, `href="/sign-in"`) {
		t.Error("the header has no sign-in link for a visitor (D171)")
	}

	// Unknown email: the same reply, no email (FR-ACC-03).
	rec := requestLink(a, h, "nobody@example.org", "192.0.2.1", "en")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/sign-in?sent=1" || len(m.sent) != 0 {
		t.Fatalf("unknown email: status %d, Location %q, %d emails", rec.Code, rec.Header().Get("Location"), len(m.sent))
	}
	body := do(h, "GET", "/sign-in?sent=1", "", nil).Body.String()
	if !strings.Contains(body, "we&#39;ve sent a link") {
		t.Error("the sign-in page doesn't say the link was sent")
	}
	// No form after sending: a password manager would submit it again.
	if strings.Contains(body, `action="/sign-in"`) || !strings.Contains(body, `href="/sign-in"`) {
		t.Error("after sending, the sign-in page should show no form and a link to a new request")
	}

	rec = requestLink(a, h, "Admin@Example.org", "192.0.2.1", "it")
	if rec.Code != http.StatusSeeOther || len(m.sent) != 1 {
		t.Fatalf("admin: status %d, %d emails", rec.Code, len(m.sent))
	}
	msg := m.sent[0]
	match := linkPath.FindStringSubmatch(msg.Body)
	if msg.To != "admin@example.org" || msg.Subject != "Il tuo link di accesso" || match == nil ||
		!strings.Contains(msg.Body, "entro 15 minuti") {
		t.Fatalf("the email: %+v", msg)
	}
	path := match[1]

	// A mailbox scanner loads the page: the link still works.
	for range 2 {
		if rec := do(h, "GET", path, "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<form method="post">`) {
			t.Fatalf("GET the link: status %d", rec.Code)
		}
	}
	// Another browser, with no cookie, signs in.
	rec = do(h, "POST", path, "", nil)
	session := sessionToken(rec)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/author" || session == "" {
		t.Fatalf("POST the link: status %d, Location %q, session %q", rec.Code, rec.Header().Get("Location"), session)
	}
	if rec := do(h, "GET", "/admin/settings", session, nil); rec.Code != http.StatusOK {
		t.Errorf("the new session: GET /admin/settings status %d", rec.Code)
	}
	// Once only.
	for _, method := range []string{"POST", "GET"} {
		rec = do(h, method, path, "", nil)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `<a href="/sign-in">`) || sessionToken(rec) != "" {
			t.Errorf("%s a used link: status %d, want 404 with \"Send a new link\"", method, rec.Code)
		}
	}

	// Within the validity only.
	requestLink(a, h, "admin@example.org", "192.0.2.1", "en")
	path = linkPath.FindStringSubmatch(m.sent[1].Body)[1]
	if _, err := a.db.Exec("UPDATE sign_in_links SET expires_at = ?", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "POST", path, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("expired link: status %d, want 404", rec.Code)
	}
}

func TestSignInUnavailable(t *testing.T) {
	a, h, _ := newAdminApp(t)
	m := &mailbox{}
	a.sendEmail = m.send
	if body := do(h, "GET", "/sign-in", "", nil).Body.String(); !strings.Contains(body, "not available yet") ||
		strings.Contains(body, `name="email"`) {
		t.Error("without email, the sign-in page shows the form")
	}
	if rec := requestLink(a, h, "admin@example.org", "192.0.2.1", "en"); rec.Code != http.StatusServiceUnavailable || len(m.sent) != 0 {
		t.Errorf("without email: status %d, %d emails; want 503 and none", rec.Code, len(m.sent))
	}
}

func TestSignInRateLimit(t *testing.T) {
	a, h, _ := newSignInApp(t)
	// Per email, from any IP address.
	for i := range 5 {
		if rec := requestLink(a, h, "admin@example.org", "192.0.2."+string(rune('1'+i)), "en"); rec.Code != http.StatusSeeOther {
			t.Fatalf("request %d: status %d", i+1, rec.Code)
		}
	}
	rec := requestLink(a, h, "ADMIN@example.org", "198.51.100.1", "en")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "Too many requests") {
		t.Errorf("6th request for the email: status %d, want 429", rec.Code)
	}
	// No form: a password manager would submit it again.
	if body := rec.Body.String(); strings.Contains(body, `action="/sign-in"`) || !strings.Contains(body, `href="/sign-in"`) {
		t.Error("when limited, the sign-in page should show no form and a link to a new request")
	}
	// Per IP address, for any email.
	for i := range 5 {
		requestLink(a, h, "user"+string(rune('a'+i))+"@example.org", "203.0.113.1", "en")
	}
	if rec := requestLink(a, h, "other@example.org", "203.0.113.1", "en"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("6th request from the IP: status %d, want 429", rec.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	l := newRateLimiter()
	t0 := time.Unix(1_800_000_000, 0)
	for i := range 3 {
		if !l.allow(t0.Add(time.Duration(i)*time.Minute), 3, "a") {
			t.Fatalf("request %d refused", i+1)
		}
	}
	if l.allow(t0.Add(59*time.Minute), 3, "a") {
		t.Error("4th request within the hour allowed")
	}
	if l.allow(t0.Add(30*time.Minute), 3, "b", "a") || !l.allow(t0.Add(30*time.Minute), 3, "b") {
		t.Error("a refused request counted for another key")
	}
	// The first request leaves the window an hour later.
	if !l.allow(t0.Add(time.Hour+time.Second), 3, "a") {
		t.Error("request after the first one's hour refused")
	}
}

// TestSignInTiming checks that the sign-in reply waits out the same time
// whether or not the email has an account (D190).
func TestSignInTiming(t *testing.T) {
	a, h, _ := newSignInApp(t)
	var waited time.Duration
	a.sleep = func(d time.Duration) { waited = d }
	for i, addr := range []string{"admin@example.org", "nobody@example.org"} {
		waited = 0
		if rec := requestLink(a, h, addr, "192.0.2."+string(rune('1'+i)), "en"); rec.Code != http.StatusSeeOther {
			t.Fatalf("%s: status %d", addr, rec.Code)
		}
		if waited <= 0 || waited > signInReplyTime {
			t.Errorf("%s: waited %v, want up to %v", addr, waited, signInReplyTime)
		}
	}
}

// TestIPKey checks that an IPv6 address counts by its /64 (D190).
func TestIPKey(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.1":                 "192.0.2.1",
		"::ffff:192.0.2.1":          "192.0.2.1",
		"2001:db8:1:2:aaaa::1":      "2001:db8:1:2::/64",
		"2001:db8:1:2:bbbb:cccc::9": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":           "2001:db8:1:3::/64",
		"not an address":            "not an address",
	} {
		if got := ipKey(in); got != want {
			t.Errorf("ipKey(%q) = %q, want %q", in, got, want)
		}
	}
}
