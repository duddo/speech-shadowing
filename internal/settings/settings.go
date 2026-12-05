// Package settings holds the runtime settings of the admin panel: public
// URL, email (SMTP), speech engines and the appendix A parameters (D65,
// 06.03 S14). They live in the database, one row per group, and in memory:
// a save takes effect at once, without a restart.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
)

// General is the group "general".
type General struct {
	// PublicURL is the address people use, e.g. https://shadowing.example.org,
	// without a trailing slash. Emailed links start with it (D124). Empty
	// until the admin sets it.
	PublicURL string `json:"public_url,omitempty"`
}

// SMTP security choices (D145). Unencrypted SMTP isn't offered.
const (
	SecuritySTARTTLS = "starttls"
	SecurityTLS      = "tls"
)

// SMTP is the group "smtp": the server that sends the emails (06.05).
type SMTP struct {
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Security string `json:"security,omitempty"` // SecuritySTARTTLS or SecurityTLS
	User     string `json:"user,omitempty"`     // empty: no authentication
	// Password is stored in readable form: it must be sent to the server
	// (NFR-SEC-08).
	Password string `json:"password,omitempty"`
	Sender   string `json:"sender,omitempty"` // the From address, e.g. no-reply@example.org
}

// Configured reports whether the email settings have been saved.
func (s SMTP) Configured() bool {
	return s.Host != "" && s.Sender != ""
}

// STT is the group "stt": the speech-to-text server (05, D119, D153).
type STT struct {
	Endpoint string `json:"endpoint,omitempty"` // base URL of an OpenAI-compatible server
	Model    string `json:"model,omitempty"`
	APIKey   string `json:"api_key,omitempty"` // optional Bearer token, stored like the SMTP password
}

// Voice is one TTS voice's server (D64, D119).
type Voice struct {
	Endpoint string `json:"endpoint,omitempty"` // base URL of an OpenAI-compatible server
	Model    string `json:"model,omitempty"`
	VoiceID  string `json:"voice_id,omitempty"`
	APIKey   string `json:"api_key,omitempty"`
}

// Voices are the codes of the four TTS voices (D47), in the order the
// panel shows them. They match the exercises.voice column.
var Voices = []string{"en-GB-f", "en-GB-m", "en-US-f", "en-US-m"}

// TTS is the group "tts": the server of each voice, by voice code.
type TTS map[string]Voice

// Settings is a snapshot of every setting. Don't modify it: Store.Get
// returns the same snapshot to every caller.
type Settings struct {
	General General
	SMTP    SMTP
	// SMTPTested is true once a test email has succeeded with the current
	// SMTP settings; saving them clears it (FR-ACC-19, D123).
	SMTPTested bool
	STT        STT
	TTS        TTS
	Params     Params
}

// EmailReady reports whether email features (sign-in by email,
// invitations) are enabled: the public URL is set and a test email has
// succeeded (FR-ACC-19, D124).
func (s *Settings) EmailReady() bool {
	return s.General.PublicURL != "" && s.SMTPTested
}

// Database keys, one row per group. A missing row means "use the defaults".
const (
	keyGeneral    = "general"
	keySMTP       = "smtp"
	keySMTPTested = "smtp_tested"
	keySTT        = "stt"
	keyTTS        = "tts"
	keyParams     = "parameters"
)

func defaults() *Settings {
	return &Settings{
		SMTP:   SMTP{Port: 587, Security: SecuritySTARTTLS},
		TTS:    TTS{},
		Params: DefaultParams(),
	}
}

// Store holds the current settings, in memory and in the database.
type Store struct {
	db  *sql.DB
	mu  sync.Mutex // one save at a time
	cur atomic.Pointer[Settings]
}

// Load reads the settings from the database. Unknown keys are ignored;
// a parameter missing or out of range gets its default.
func Load(ctx context.Context, db *sql.DB) (*Store, error) {
	s := defaults()
	rows, err := db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("load settings: %w", err)
		}
		var target any
		switch key {
		case keyGeneral:
			target = &s.General
		case keySMTP:
			target = &s.SMTP
		case keySMTPTested:
			target = &s.SMTPTested
		case keySTT:
			target = &s.STT
		case keyTTS:
			target = &s.TTS
		case keyParams:
			var stored map[string]float64
			if err := json.Unmarshal([]byte(value), &stored); err != nil {
				return nil, fmt.Errorf("load settings %q: %w", key, err)
			}
			s.Params = paramsFrom(stored)
			continue
		default:
			continue
		}
		if err := json.Unmarshal([]byte(value), target); err != nil {
			return nil, fmt.Errorf("load settings %q: %w", key, err)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	st := &Store{db: db}
	st.cur.Store(s)
	return st, nil
}

// Get returns the current settings. The snapshot never changes: a save
// replaces it with a new one.
func (st *Store) Get() *Settings {
	return st.cur.Load()
}

// SaveGeneral saves the group "general".
func (st *Store) SaveGeneral(ctx context.Context, g General) error {
	return st.save(ctx, func(s *Settings) { s.General = g },
		row{keyGeneral, g})
}

// SaveSMTP saves the group "smtp". It clears SMTPTested: changed settings
// must be tested again (D123).
func (st *Store) SaveSMTP(ctx context.Context, m SMTP) error {
	return st.save(ctx, func(s *Settings) { s.SMTP, s.SMTPTested = m, false },
		row{keySMTP, m}, row{keySMTPTested, false})
}

// SetSMTPTested records that a test email has succeeded with the SMTP
// settings tested (FR-ACC-19). If they have been changed meanwhile, it does
// nothing: the test says nothing about the new ones.
func (st *Store) SetSMTPTested(ctx context.Context, tested SMTP) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Load().SMTP != tested {
		return nil
	}
	return st.saveLocked(ctx, func(s *Settings) { s.SMTPTested = true },
		row{keySMTPTested, true})
}

// SaveSTT saves the group "stt".
func (st *Store) SaveSTT(ctx context.Context, e STT) error {
	return st.save(ctx, func(s *Settings) { s.STT = e },
		row{keySTT, e})
}

// SaveTTS saves the group "tts".
func (st *Store) SaveTTS(ctx context.Context, t TTS) error {
	t = maps.Clone(t) // the caller's map must not change the snapshot
	return st.save(ctx, func(s *Settings) { s.TTS = t },
		row{keyTTS, t})
}

// SaveParams saves the group "parameters".
func (st *Store) SaveParams(ctx context.Context, p Params) error {
	return st.save(ctx, func(s *Settings) { s.Params = p },
		row{keyParams, p.values})
}

type row struct {
	key   string
	value any // encoded as JSON
}

// save writes rows in one transaction, then replaces the snapshot with a
// copy changed by apply.
func (st *Store) save(ctx context.Context, apply func(*Settings), rows ...row) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.saveLocked(ctx, apply, rows...)
}

// saveLocked is save for a caller that holds st.mu.
func (st *Store) saveLocked(ctx context.Context, apply func(*Settings), rows ...row) error {
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	defer tx.Rollback()
	for _, r := range rows {
		value, err := json.Marshal(r.value)
		if err != nil {
			return fmt.Errorf("save settings %q: %w", r.key, err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
			r.key, string(value))
		if err != nil {
			return fmt.Errorf("save settings %q: %w", r.key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	next := *st.cur.Load()
	apply(&next)
	st.cur.Store(&next)
	return nil
}
