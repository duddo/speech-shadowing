package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// The settings panel, S14 (D65, FR-ACC-19). One form per group, each saved
// on its own. Saving redirects back to the page; invalid input shows the
// page again with the messages (06.02). Without htmx the test email also
// redirects; with htmx a failure shows its reason in place.

// settingsData is what the settings page shows.
type settingsData struct {
	// Values holds every field's value, by form field name. Secrets are
	// never sent back (S14): their fields stay empty.
	Values map[string]string
	// Errors holds the invalid fields of the group just submitted.
	Errors map[string]settings.FieldError
	// SecretSet tells which secret fields have a stored value.
	SecretSet map[string]bool
	Saved     string // the group just saved, from ?saved=
	// Regenerated is how many segments "Regenerate all TTS" queued, from
	// ?regenerated= (D64).
	Regenerated string
	Params      []paramRow
	Voices      []string

	SMTPConfigured bool
	PublicURLSet   bool
	SMTPTested     bool
	TestFailed     bool   // ?test=failed: a test email failed, without htmx
	TestError      string // why the test email failed, with htmx
	AdminEmail     string

	// The engines' tests (D96).
	STTConfigured bool
	TestVoices    []string // the voices with a server
	TestVoice     string   // the voice chosen for the voice test
	TestText      string   // the voice test's text
	UploadMaxMB   int
	TextMax       int         // characters of the voice test's text
	STTTest       *engineTest // the result of a test, or nil
	TTSTest       *engineTest
}

// paramRow is one parameter's field.
type paramRow struct {
	Key, Unit                      string
	Value, Default, Min, Max, Step string
}

// Form fields of the secrets.
var secretFields = map[string]bool{"smtp_password": true, "stt_api_key": true}

func init() {
	for _, code := range settings.Voices {
		secretFields[code+".api_key"] = true
	}
}

// formValues returns the form fields' values from the settings.
func formValues(s *settings.Settings) map[string]string {
	v := map[string]string{
		"public_url":    s.General.PublicURL,
		"smtp_host":     s.SMTP.Host,
		"smtp_port":     strconv.Itoa(s.SMTP.Port),
		"smtp_security": s.SMTP.Security,
		"smtp_user":     s.SMTP.User,
		"smtp_sender":   s.SMTP.Sender,
		"stt_endpoint":  s.STT.Endpoint,
		"stt_model":     s.STT.Model,
	}
	for _, code := range settings.Voices {
		voice := s.TTS[code]
		v[code+".endpoint"] = voice.Endpoint
		v[code+".model"] = voice.Model
		v[code+".voice_id"] = voice.VoiceID
	}
	for _, p := range settings.ParamList {
		v[p.Key] = settings.FormatNumber(s.Params.Value(p.Key))
	}
	return v
}

// newSettingsData returns the page's data: values are the fields to show,
// errs the invalid ones.
func (a *app) newSettingsData(r *http.Request, values map[string]string, errs map[string]settings.FieldError) settingsData {
	s := a.settings.Get()
	acc, _ := signedIn(r)
	d := settingsData{
		Values: values,
		Errors: errs,
		SecretSet: map[string]bool{
			"smtp_password": s.SMTP.Password != "",
			"stt_api_key":   s.STT.APIKey != "",
		},
		Saved:          r.URL.Query().Get("saved"),
		Regenerated:    r.URL.Query().Get("regenerated"),
		Voices:         settings.Voices,
		SMTPConfigured: s.SMTP.Configured(),
		PublicURLSet:   s.General.PublicURL != "",
		SMTPTested:     s.SMTPTested,
		TestFailed:     r.URL.Query().Get("test") == "failed",
		AdminEmail:     acc.Email,
		STTConfigured:  s.STT.Endpoint != "",
		TestText:       sampleText,
		UploadMaxMB:    int(s.Params.UploadMax() >> 20),
		TextMax:        s.Params.SegmentTextMax(),
	}
	for _, code := range settings.Voices {
		d.SecretSet[code+".api_key"] = s.TTS[code].APIKey != ""
		if s.TTS[code].Endpoint != "" {
			d.TestVoices = append(d.TestVoices, code)
		}
	}
	for _, p := range settings.ParamList {
		d.Params = append(d.Params, paramRow{
			Key:     p.Key,
			Unit:    string(p.Unit),
			Value:   values[p.Key],
			Default: settings.FormatNumber(p.Default),
			Min:     settings.FormatNumber(p.Min),
			Max:     settings.FormatNumber(p.Max),
			Step:    settings.FormatNumber(p.Step),
		})
	}
	return d
}

// settingsPage shows the settings panel (S14).
func (a *app) settingsPage(w http.ResponseWriter, r *http.Request) {
	values := formValues(a.settings.Get())
	a.render(w, r, http.StatusOK, "settings", a.newSettingsData(r, values, nil))
}

// saveSettings saves one group: general, smtp, stt, tts or parameters
// (06.02).
func (a *app) saveSettings(w http.ResponseWriter, r *http.Request) {
	group := r.PathValue("group")
	if err := r.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	field := func(name string) string { return strings.TrimSpace(r.PostForm.Get(name)) }
	cur := a.settings.Get()
	errs := map[string]settings.FieldError{}
	var save func(context.Context) error

	switch group {
	case "general":
		u, ok := parseURL(field("public_url"), false)
		if !ok {
			errs["public_url"] = settings.FieldError{Field: "public_url", Key: "settings.error.public_url"}
		}
		save = func(ctx context.Context) error {
			return a.settings.SaveGeneral(ctx, settings.General{PublicURL: u})
		}

	case "smtp":
		m := settings.SMTP{
			Host:     field("smtp_host"),
			Security: field("smtp_security"),
			User:     field("smtp_user"),
			Password: r.PostForm.Get("smtp_password"), // spaces may be part of it
			Sender:   field("smtp_sender"),
		}
		if m.Host == "" || strings.ContainsAny(m.Host, " /:") {
			errs["smtp_host"] = settings.FieldError{Field: "smtp_host", Key: "settings.error.host"}
		}
		port, err := strconv.Atoi(field("smtp_port"))
		if err != nil || port < 1 || port > 65535 {
			errs["smtp_port"] = settings.FieldError{Field: "smtp_port", Key: "settings.error.range", Min: "1", Max: "65535"}
		}
		m.Port = port
		if m.Security != settings.SecuritySTARTTLS && m.Security != settings.SecurityTLS {
			m.Security = settings.SecuritySTARTTLS
		}
		if !accounts.ValidEmail(m.Sender) {
			errs["smtp_sender"] = settings.FieldError{Field: "smtp_sender", Key: "settings.error.email"}
		}
		if m.Password == "" { // empty keeps the stored password (S14)
			m.Password = cur.SMTP.Password
		}
		save = func(ctx context.Context) error { return a.settings.SaveSMTP(ctx, m) }

	case "stt":
		e := settings.STT{Model: field("stt_model"), APIKey: field("stt_api_key")}
		var ok bool
		if e.Endpoint, ok = parseURL(field("stt_endpoint"), true); !ok {
			errs["stt_endpoint"] = settings.FieldError{Field: "stt_endpoint", Key: "settings.error.endpoint"}
		}
		if e.APIKey == "" {
			e.APIKey = cur.STT.APIKey
		}
		save = func(ctx context.Context) error { return a.settings.SaveSTT(ctx, e) }

	case "tts":
		t := settings.TTS{}
		for _, code := range settings.Voices {
			v := settings.Voice{
				Model:   field(code + ".model"),
				VoiceID: field(code + ".voice_id"),
				APIKey:  field(code + ".api_key"),
			}
			var ok bool
			if v.Endpoint, ok = parseURL(field(code+".endpoint"), true); !ok {
				errs[code+".endpoint"] = settings.FieldError{Field: code + ".endpoint", Key: "settings.error.endpoint"}
			}
			if v.APIKey == "" {
				v.APIKey = cur.TTS[code].APIKey
			}
			t[code] = v
		}
		save = func(ctx context.Context) error { return a.settings.SaveTTS(ctx, t) }

	case "parameters":
		form := map[string]string{}
		for _, p := range settings.ParamList {
			form[p.Key] = r.PostForm.Get(p.Key)
		}
		p, perrs := settings.ParseParams(form)
		errs = perrs
		save = func(ctx context.Context) error { return a.settings.SaveParams(ctx, p) }

	default:
		a.notFound(w, r)
		return
	}

	if len(errs) > 0 {
		// Show the page again: this group with what was entered, the others
		// as stored.
		values := formValues(cur)
		for name := range r.PostForm {
			if !secretFields[name] {
				values[name] = r.PostForm.Get(name)
			}
		}
		a.render(w, r, http.StatusBadRequest, "settings", a.newSettingsData(r, values, errs))
		return
	}
	if err := save(r.Context()); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.logger.Info("settings saved", "group", group)
	http.Redirect(w, r, "/admin/settings?saved="+group+"#"+group, http.StatusSeeOther)
}

// parseURL checks a URL typed in the settings and returns it without a
// trailing slash. Empty is valid: the setting isn't set. It must be http or
// https with a host, and no query or fragment. A public URL has no path
// either; an engine's endpoint may have one, for a server under a prefix.
func parseURL(raw string, pathAllowed bool) (string, bool) {
	if raw == "" {
		return "", true
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	path := strings.TrimRight(u.Path, "/")
	if path != "" && !pathAllowed {
		return "", false
	}
	return u.Scheme + "://" + u.Host + path, true
}

// testEmail sends the test email to the admin, in the admin's language,
// with the saved SMTP settings (FR-ACC-19, 06.05). Success enables the email
// features if the public URL is set; it is needed first, for the footer.
func (a *app) testEmail(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	htmx := r.Header.Get("HX-Request") == "true"
	if !s.SMTP.Configured() || s.General.PublicURL == "" {
		// The page offers no button then.
		http.Redirect(w, r, "/admin/settings#smtp", http.StatusSeeOther)
		return
	}
	acc, _ := signedIn(r)
	lang := requestLang(a.catalog, r)
	subject, err := lang.T("email.test.subject")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	body, err := lang.T("email.test.body")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	srv := email.Server{SMTP: s.SMTP, PublicURL: s.General.PublicURL, Timeout: s.Params.ExternalTimeout()}
	err = a.sendEmail(r.Context(), srv, email.Message{To: acc.Email, Subject: subject, Body: body})
	if err != nil {
		a.logger.Warn("test email failed", "err", email.Redact(err.Error()))
		if htmx {
			data := a.newSettingsData(r, formValues(s), nil)
			data.TestError = err.Error()
			a.renderFragment(w, r, http.StatusOK, "settings", "smtp-test", data)
			return
		}
		http.Redirect(w, r, "/admin/settings?test=failed#smtp", http.StatusSeeOther)
		return
	}
	if err := a.settings.SetSMTPTested(r.Context(), s.SMTP); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.logger.Info("test email sent")
	if htmx {
		// The whole page changes: the banner goes, the status shows.
		w.Header().Set("HX-Refresh", "true")
		return
	}
	http.Redirect(w, r, "/admin/settings#smtp", http.StatusSeeOther)
}
