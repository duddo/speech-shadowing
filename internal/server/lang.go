package server

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/duddo/speech-shadowing/internal/i18n"
)

// langCookie keeps the UI language chosen with the switch (FR-I18N-04, D45).
// It is set only when the switch is pressed (D151).
const langCookie = "lang"

// langCookieMaxAge is the language cookie's lifetime in seconds: 12 months
// (D141). It is an appendix A parameter; T10 makes it configurable.
const langCookieMaxAge = 365 * 24 * 60 * 60

// requestLang returns the UI language of a request: the one chosen with the
// switch, if the cookie names one of ours, else the browser's preference
// (FR-I18N-03, FR-I18N-04).
func requestLang(catalog *i18n.Catalog, r *http.Request) *i18n.Lang {
	if c, err := r.Cookie(langCookie); err == nil {
		if lang, ok := catalog.Lookup(c.Value); ok {
			return lang
		}
	}
	return catalog.Negotiate(r.Header.Get("Accept-Language"))
}

// setLang handles the language switch, POST /lang: it saves the chosen
// language in the cookie and goes back to the page in the form's return
// field (06.02, D99).
func setLang(catalog *i18n.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lang, ok := catalog.Lookup(r.PostFormValue("lang"))
		if !ok {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     langCookie,
			Value:    lang.Code,
			Path:     "/",
			MaxAge:   langCookieMaxAge,
			Secure:   true,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, localPath(r.PostFormValue("return")), http.StatusSeeOther)
	}
}

// localPath returns p if it is a path on this site, and "/" otherwise, so
// the switch can't send the browser to another site (open redirect).
// Browsers read "//host" as another host, and also "/\host", because they
// treat a backslash as a slash and drop tabs and newlines.
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.ContainsFunc(p, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
		return "/"
	}
	return p
}
