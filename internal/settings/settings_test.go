package settings

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
)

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

func load(t *testing.T, db *sql.DB) *Store {
	t.Helper()
	st, err := Load(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestDefaults(t *testing.T) {
	s := load(t, newTestDB(t)).Get()
	if s.SMTP.Port != 587 || s.SMTP.Security != SecuritySTARTTLS || s.SMTP.Configured() || s.EmailReady() {
		t.Errorf("new database: SMTP %+v, email ready %v; want port 587, STARTTLS, not configured, not ready", s.SMTP, s.EmailReady())
	}
	if got := s.Params.SessionLifetime(); got != 30*24*time.Hour {
		t.Errorf("session lifetime %v, want 30 days", got)
	}
	for _, p := range ParamList {
		if p.check(p.Default) != "" {
			t.Errorf("%s: default %v is outside its own range", p.Key, p.Default)
		}
	}
}

func TestSaveAndReload(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	st := load(t, db)
	before := st.Get()

	smtp := SMTP{Host: "smtp.example.org", Port: 465, Security: SecurityTLS, User: "u", Password: "p", Sender: "no-reply@example.org"}
	params, errs := ParseParams(map[string]string{})
	if len(errs) == 0 {
		t.Fatal("empty form: no errors")
	}
	form := map[string]string{}
	for _, p := range ParamList {
		form[p.Key] = FormatNumber(p.Default)
	}
	form["session_lifetime_days"] = "7"
	if params, errs = ParseParams(form); len(errs) > 0 {
		t.Fatalf("defaults with a change: errors %v", errs)
	}
	for _, err := range []error{
		st.SaveGeneral(ctx, General{PublicURL: "https://shadowing.example.org"}),
		st.SaveSMTP(ctx, smtp),
		st.SetSMTPTested(ctx, smtp),
		st.SaveSTT(ctx, STT{Endpoint: "http://stt:8000", Model: "small.en"}),
		st.SaveTTS(ctx, TTS{"en-GB-f": {Endpoint: "http://tts:8880", Model: "kokoro", VoiceID: "bf_emma"}}),
		st.SaveParams(ctx, params),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if before.General.PublicURL != "" || before.Params.SessionLifetime() != 30*24*time.Hour {
		t.Errorf("an earlier snapshot changed: %+v", before.General)
	}

	for name, s := range map[string]*Settings{"in memory": st.Get(), "reloaded": load(t, db).Get()} {
		if !s.EmailReady() || s.SMTP != smtp || s.STT.Model != "small.en" || s.TTS["en-GB-f"].VoiceID != "bf_emma" {
			t.Errorf("%s: %+v", name, s)
		}
		if got := s.Params.SessionLifetime(); got != 7*24*time.Hour {
			t.Errorf("%s: session lifetime %v, want 7 days", name, got)
		}
	}

	// Saving SMTP clears the test (D123); a test of the old settings
	// doesn't count for the new ones.
	changed := smtp
	changed.Host = "mail.example.org"
	if err := st.SaveSMTP(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSMTPTested(ctx, smtp); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*Settings{"in memory": st.Get(), "reloaded": load(t, db).Get()} {
		if s.SMTPTested || s.EmailReady() {
			t.Errorf("%s: after saving SMTP, tested %v; want false", name, s.SMTPTested)
		}
	}
}

func TestStoredParamOutOfRange(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('parameters', '{"session_lifetime_days": 9999, "tts_retries": 3}')`); err != nil {
		t.Fatal(err)
	}
	p := load(t, db).Get().Params
	if p.SessionLifetime() != 30*24*time.Hour || p.TTSRetries() != 3 {
		t.Errorf("session lifetime %v, retries %d; want the default for the invalid one, 3 for the valid one",
			p.SessionLifetime(), p.TTSRetries())
	}
}

func TestParseParams(t *testing.T) {
	valid := func() map[string]string {
		form := map[string]string{}
		for _, p := range ParamList {
			form[p.Key] = FormatNumber(p.Default)
		}
		return form
	}
	tests := []struct {
		name, key, value string
		wantErr          string // the error's key on the field; "" for none
	}{
		{"defaults", "", "", ""},
		{"decimal comma", "recording_min_s", "0,5", ""},
		{"zero retries", "tts_retries", "0", ""},
		{"not a number", "segments_max", "many", "settings.error.number"},
		{"below the range", "session_lifetime_days", "0", "settings.error.range"},
		{"above the range", "upload_max_mb", "51", "settings.error.range"},
		{"not a whole number", "segments_max", "10.5", "settings.error.step"},
		{"off the step", "slow_speed", "0.72", "settings.error.step"},
		{"nickname max below 20 (D146)", "nickname_max_chars", "19", "settings.error.range"},
		{"red not below yellow", "score_red_max_pct", "66", "settings.error.red_below_yellow"},
		{"min not below the floor", "recording_min_s", "5", "settings.error.min_below_floor"},
	}
	for _, tt := range tests {
		form := valid()
		if tt.key != "" {
			form[tt.key] = tt.value
		}
		_, errs := ParseParams(form)
		got := errs[tt.key].Key
		if got != tt.wantErr || (tt.wantErr == "" && len(errs) > 0) {
			t.Errorf("%s: errors %v, want %q on %s", tt.name, errs, tt.wantErr, tt.key)
		}
	}
}
