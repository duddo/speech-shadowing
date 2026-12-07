package server

import (
	"net/http"
	"time"
)

// themeCookie keeps the colour theme chosen with the switch (D184). It is
// set only when the switch is pressed, like the language cookie (D151).
// Without it the page follows the device's setting.
const themeCookie = "theme"

// requestTheme returns the theme chosen with the switch, "light" or "dark",
// or "" to follow the device.
func requestTheme(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil && (c.Value == "light" || c.Value == "dark") {
		return c.Value
	}
	return ""
}

// setTheme handles the theme switch, POST /theme: it saves the chosen theme
// in the cookie, for as long as the language cookie (D184), and goes back
// to the page in the form's return field, as the language switch does.
func (a *app) setTheme(w http.ResponseWriter, r *http.Request) {
	theme := r.PostFormValue("theme")
	if theme != "light" && theme != "dark" {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     themeCookie,
		Value:    theme,
		Path:     "/",
		MaxAge:   monthsInSeconds(time.Now(), a.settings.Get().Params.LangCookieMonths()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, localPath(r.PostFormValue("return")), http.StatusSeeOther)
}
