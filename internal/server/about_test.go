package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStaticPages checks About and the author terms in each language (S18,
// S19), the periods About quotes from the settings, and the footer link
// to About (D86) and version (D208).
func TestStaticPages(t *testing.T) {
	a, h, admin := newAdminApp(t)
	a.version = "v1.2.3-t24.1"
	if rec := do(h, "POST", "/admin/settings/parameters", admin, paramsForm("learner_inactivity_months", "7")); rec.Code != http.StatusSeeOther {
		t.Fatalf("saving the parameters: status %d", rec.Code)
	}
	for _, tt := range []struct {
		lang, path string
		want       []string
	}{
		{"en", "/about", []string{"<h1>About</h1>", "Your privacy, in short", "Privacy notice",
			"for 7 months", "WCAG"}},
		{"it", "/about", []string{"<h1>Informazioni</h1>", "La tua privacy, in breve", "Informativa sulla privacy",
			"per 7 mesi", "WCAG"}},
		{"en", "/terms", []string{"<h1>Terms for authors</h1>", "No full song lyrics"}},
		{"it", "/terms", []string{"<h1>Condizioni per gli autori</h1>", "Niente testi completi di canzoni"}},
	} {
		r := httptest.NewRequest(http.MethodGet, tt.path, nil)
		r.AddCookie(&http.Cookie{Name: "lang", Value: tt.lang})
		rec := send(h, r)
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s in %s: status %d", tt.path, tt.lang, rec.Code)
		}
		for _, want := range append(tt.want, `<footer class="site-footer">`, `href="/about"`, ">v1.2.3-t24.1</span>") {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s in %s lacks %q", tt.path, tt.lang, want)
			}
		}
	}
}
