// Package engine talks to the speech engines (05, ADR 005, D63): speech to
// text and text to speech, through the OpenAI-compatible HTTP API. It uses
// only what such servers have in common: for STT, a WAV file in and plain
// text out; for TTS, text and a voice in, WAV out.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duddo/speech-shadowing/internal/settings"
)

// STT turns speech into text.
type STT interface {
	// Transcribe returns the words spoken in wav, a WAV file, in the
	// language lang, e.g. "en" (D126).
	Transcribe(ctx context.Context, wav []byte, lang string) (string, error)
}

// TTS turns text into speech.
type TTS interface {
	// Speak returns text spoken by a voice, by its code (settings.Voices),
	// as a WAV file.
	Speak(ctx context.Context, voice, text string) ([]byte, error)
}

// ErrNotConfigured is the error when the settings have no server for the
// request: no STT endpoint, or none for the voice.
var ErrNotConfigured = errors.New("no server configured")

// Size limits of a server's reply.
const (
	maxTextReply  = 1 << 20  // a transcript
	maxAudioReply = 32 << 20 // speech for one segment, at most a few MB
	maxErrorShown = 200      // characters of an error reply kept in the error
)

// OpenAI is the adapter for both directions. Each call reads the current
// settings: a change in the panel applies to the next call. Every call is
// logged with its duration and the audio's length (D96), never with the
// text.
type OpenAI struct {
	settings *settings.Store
	logger   *slog.Logger
	client   *http.Client
}

// New returns the adapter, reading its settings from store. Its client
// doesn't follow redirects (D189): a 3xx is the reply, and fails as one. A
// redirect would send the request, a learner's recording too, to an
// address that isn't in the settings.
func New(store *settings.Store, logger *slog.Logger) *OpenAI {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &OpenAI{settings: store, logger: logger, client: client}
}

// Transcribe sends wav to the STT server's /v1/audio/transcriptions. The
// file must be in a format the server reads: the app sends WAV (ADR 005).
func (e *OpenAI) Transcribe(ctx context.Context, wav []byte, lang string) (string, error) {
	s := e.settings.Get()
	if s.STT.Endpoint == "" {
		return "", ErrNotConfigured
	}
	length, err := WAVDuration(wav)
	if err != nil {
		return "", err
	}
	start := time.Now()
	text, err := e.transcribe(ctx, s.STT, s.Params.ExternalTimeout(), wav, lang)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		e.logger.Warn("transcription failed", "duration", took, "audio", length.Round(time.Millisecond), "err", err)
		return "", err
	}
	e.logger.Info("transcription", "duration", took, "audio", length.Round(time.Millisecond))
	return text, nil
}

func (e *OpenAI) transcribe(ctx context.Context, cfg settings.STT, timeout time.Duration, wav []byte, lang string) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="audio.wav"`},
		"Content-Type":        {"audio/wav"},
	})
	if err != nil {
		return "", err
	}
	part.Write(wav)
	if cfg.Model != "" {
		mw.WriteField("model", cfg.Model)
	}
	mw.WriteField("language", lang)
	mw.WriteField("response_format", "text")
	if err := mw.Close(); err != nil {
		return "", err
	}

	reply, header, err := e.post(ctx, timeout, cfg.Endpoint+"/v1/audio/transcriptions", cfg.APIKey,
		mw.FormDataContentType(), &body, maxTextReply)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(header.Get("Content-Type"), "application/json") {
		return strings.TrimSpace(string(reply)), nil
	}
	// A JSON reply: a server that ignores response_format, or one that
	// reports an error with status 200, as the whisper.cpp server does.
	var r struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(reply, &r); err != nil {
		return "", fmt.Errorf("reply: %w", err)
	}
	if r.Text == nil { // e.g. {"error": "..."}
		return "", fmt.Errorf("server replied: %s", shorten(reply))
	}
	return strings.TrimSpace(*r.Text), nil
}

// Speak asks the voice's TTS server, at /v1/audio/speech, to speak text as
// WAV. A header with placeholder sizes, from a server that streams, is
// fixed.
func (e *OpenAI) Speak(ctx context.Context, voice, text string) ([]byte, error) {
	s := e.settings.Get()
	cfg := s.TTS[voice]
	if cfg.Endpoint == "" {
		return nil, ErrNotConfigured
	}
	start := time.Now()
	wav, length, err := e.speak(ctx, cfg, s.Params.ExternalTimeout(), text)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		e.logger.Warn("speech failed", "voice", voice, "duration", took, "err", err)
		return nil, err
	}
	e.logger.Info("speech", "voice", voice, "duration", took, "audio", length.Round(time.Millisecond))
	return wav, nil
}

func (e *OpenAI) speak(ctx context.Context, cfg settings.Voice, timeout time.Duration, text string) ([]byte, time.Duration, error) {
	req, err := json.Marshal(struct {
		Model  string `json:"model,omitempty"`
		Input  string `json:"input"`
		Voice  string `json:"voice,omitempty"`
		Format string `json:"response_format"`
	}{cfg.Model, text, cfg.VoiceID, "wav"})
	if err != nil {
		return nil, 0, err
	}
	wav, _, err := e.post(ctx, timeout, cfg.Endpoint+"/v1/audio/speech", cfg.APIKey,
		"application/json", bytes.NewReader(req), maxAudioReply)
	if err != nil {
		return nil, 0, err
	}
	info, err := parseWAV(wav)
	if err != nil {
		return nil, 0, fmt.Errorf("reply: %w", err)
	}
	if info.dataSize == 0 {
		return nil, 0, errors.New("reply: no audio")
	}
	fixSizes(wav, info)
	return wav, info.duration(), nil
}

// post sends a request and returns the reply's body, at most limit bytes,
// and its header. A status other than 2xx is an error with the start of
// the reply, which usually says what is wrong.
func (e *OpenAI) post(ctx context.Context, timeout time.Duration, url, apiKey, contentType string, body io.Reader, limit int64) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, nil, timedOut(ctx, timeout, err)
	}
	defer resp.Body.Close()
	reply, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, timedOut(ctx, timeout, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if len(reply) == 0 {
			return nil, nil, fmt.Errorf("server replied %s", resp.Status)
		}
		return nil, nil, fmt.Errorf("server replied %s: %s", resp.Status, shorten(reply))
	}
	if int64(len(reply)) > limit {
		return nil, nil, fmt.Errorf("reply larger than %d MB", limit>>20)
	}
	return reply, resp.Header, nil
}

// timedOut replaces err with a plain message if the time limit has passed
// (D118).
func timedOut(ctx context.Context, timeout time.Duration, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("no reply within %s", timeout)
	}
	return err
}

// shorten returns the start of a reply as one line, for an error message.
func shorten(reply []byte) string {
	s := strings.Join(strings.Fields(string(reply)), " ")
	if len(s) <= maxErrorShown {
		return s
	}
	cut := maxErrorShown
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}
