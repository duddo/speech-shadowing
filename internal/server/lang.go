package server

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/duddo/speech-shadowing/internal/i18n"
)

// langCookie keeps the UI language chosen with the switch (FR-I18N-04, D45).
// It is set only when the switch is pressed (D151).
const langCookie = "lang"

// requestLang returns the UI language of a request: the one chosen with the
// switch, if the cookie names one of ours, else the browser's preference
// (FR-I18N-03, FR-I18N-04).
func requestLang(catalog *i18n.Catalog, r *http.Request) *i18n.Lang {
	if c, err := r.Cookie(langCookie); err == nil {
		if lang, ok := catalog.Lookup(c.Value); ok {
			return lang
		}
	}
	return negotiate(catalog, r.Header.Get("Accept-Language"))
}

// negotiate picks the starting language from an Accept-Language header: the
// first of our languages in the browser's order of preference, or the
// default if there is none (FR-I18N-03, D28). With Italian and English this
// is "Italian if Italian comes before English, English otherwise".
func negotiate(catalog *i18n.Catalog, acceptLanguage string) *i18n.Lang {
	type pref struct {
		code string
		q    float64
	}
	var prefs []pref
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag, params, _ := strings.Cut(part, ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			var err error
			if q, err = strconv.ParseFloat(v, 64); err != nil {
				continue
			}
		}
		if q <= 0 { // q=0 means "not this language"
			continue
		}
		primary, _, _ := strings.Cut(strings.TrimSpace(tag), "-") // "it-IT" → "it"
		prefs = append(prefs, pref{strings.ToLower(primary), q})
	}
	// Browsers list languages by preference already; sorting by q also
	// covers headers that don't.
	slices.SortStableFunc(prefs, func(a, b pref) int { return cmp.Compare(b.q, a.q) })
	for _, p := range prefs {
		if lang, ok := catalog.Lookup(p.code); ok {
			return lang
		}
	}
	lang, _ := catalog.Lookup(i18n.Default) // Load makes sure it exists
	return lang
}

// setLang handles the language switch, POST /lang: it saves the chosen
// language in the cookie, for the months of the appendix A parameter
// (D141), and goes back to the page in the form's return field (06.02,
// D99).
func (a *app) setLang(w http.ResponseWriter, r *http.Request) {
	lang, ok := a.catalog.Lookup(r.PostFormValue("lang"))
	if !ok {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     langCookie,
		Value:    lang.Code,
		Path:     "/",
		MaxAge:   monthsInSeconds(time.Now(), a.settings.Get().Params.LangCookieMonths()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, localPath(r.PostFormValue("return")), http.StatusSeeOther)
}

// monthsInSeconds returns how many seconds there are from now to the same
// day n months later, for a cookie's Max-Age.
func monthsInSeconds(now time.Time, n int) int {
	return int(now.AddDate(0, n, 0).Sub(now) / time.Second)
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
