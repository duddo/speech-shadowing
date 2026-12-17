package engine

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// wav returns a WAV file of 16 kHz, 16-bit mono with n bytes of audio
// (32000 bytes a second). With list, a LIST chunk comes before the data;
// with placeholder, the sizes are 0xFFFFFFFF, as a streaming server writes
// them.
func wav(n int, list, placeholder bool) []byte {
	le := binary.LittleEndian
	b := []byte("RIFF\x00\x00\x00\x00WAVE")
	b = append(b, "fmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1)     // PCM
	b = le.AppendUint16(b, 1)     // mono
	b = le.AppendUint32(b, 16000) // sample rate
	b = le.AppendUint32(b, 32000) // byte rate
	b = le.AppendUint16(b, 2)     // block align
	b = le.AppendUint16(b, 16)    // bits per sample
	if list {
		b = append(b, "LIST\x05\x00\x00\x00INFOx\x00"...) // odd size, padded
	}
	b = append(b, "data"...)
	size := uint32(n)
	if placeholder {
		size = 0xFFFFFFFF
	}
	b = le.AppendUint32(b, size)
	b = append(b, make([]byte, n)...)
	riff := uint32(len(b) - 8)
	if placeholder {
		riff = 0xFFFFFFFF
	}
	le.PutUint32(b[4:], riff)
	return b
}

func TestWAVDuration(t *testing.T) {
	tests := []struct {
		name string
		b    []byte
		want time.Duration // -1: ErrNotWAV
	}{
		{"plain", wav(48000, false, false), 1500 * time.Millisecond},
		{"LIST chunk first", wav(32000, true, false), time.Second},
		{"placeholder sizes", wav(16000, false, true), 500 * time.Millisecond},
		{"no audio", wav(0, false, false), 0},
		{"MP3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), -1},
		{"empty", nil, -1},
		{"no data chunk", wav(10, false, false)[:36], -1},
		{"no format chunk", []byte("RIFF\x0c\x00\x00\x00WAVEdata\x00\x00\x00\x00"), -1},
	}
	for _, tt := range tests {
		got, err := WAVDuration(tt.b)
		if tt.want < 0 {
			if !errors.Is(err, ErrNotWAV) {
				t.Errorf("%s: %v, %v; want ErrNotWAV", tt.name, got, err)
			}
		} else if err != nil || got != tt.want {
			t.Errorf("%s: %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
}

// newEngine returns an adapter whose settings point every server to url,
// with the API key "k3y".
func newEngine(t *testing.T, url string) *OpenAI {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, _, err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSTT(ctx, settings.STT{Endpoint: url, Model: "small.en", APIKey: "k3y"}); err != nil {
		t.Fatal(err)
	}
	voice := settings.Voice{Endpoint: url, Model: "kokoro", VoiceID: "bf_emma", APIKey: "k3y"}
	if err := store.SaveTTS(ctx, settings.TTS{"en-GB-f": voice}); err != nil {
		t.Fatal(err)
	}
	return New(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestTranscribe(t *testing.T) {
	var reply func(w http.ResponseWriter)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer k3y" {
			http.Error(w, "wrong path or key", http.StatusNotFound)
			return
		}
		f, h, err := r.FormFile("file")
		if err != nil || h.Header.Get("Content-Type") != "audio/wav" {
			http.Error(w, "no WAV file", http.StatusBadRequest)
			return
		}
		f.Close()
		for field, want := range map[string]string{"model": "small.en", "language": "en", "response_format": "text"} {
			if got := r.FormValue(field); got != want {
				http.Error(w, field+"="+got, http.StatusBadRequest)
				return
			}
		}
		reply(w)
	}))
	defer srv.Close()
	e := newEngine(t, srv.URL)
	ctx := context.Background()

	tests := []struct {
		name    string
		reply   func(w http.ResponseWriter)
		want    string
		wantErr string
	}{
		{"plain text", func(w http.ResponseWriter) { io.WriteString(w, " Hello there.\n") }, "Hello there.", ""},
		{"JSON", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"text": "Hello there."}`)
		}, "Hello there.", ""},
		{"JSON error with 200", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"error": "failed to read audio data"}`)
		}, "", "failed to read audio data"},
		{"error status", func(w http.ResponseWriter) {
			http.Error(w, strings.Repeat("model not found ", 50), http.StatusInternalServerError)
		}, "", "server replied 500 Internal Server Error: model not found model"},
	}
	for _, tt := range tests {
		reply = tt.reply
		got, err := e.Transcribe(ctx, wav(32000, false, false), "en")
		if tt.wantErr == "" && (err != nil || got != tt.want) {
			t.Errorf("%s: %q, %v; want %q", tt.name, got, err, tt.want)
		}
		if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr) || len(err.Error()) > 300) {
			t.Errorf("%s: error %v; want a short one with %q", tt.name, err, tt.wantErr)
		}
	}

	if _, err := e.Transcribe(ctx, []byte("not audio"), "en"); !errors.Is(err, ErrNotWAV) {
		t.Errorf("not a WAV file: %v; want ErrNotWAV", err)
	}
	if err := e.settings.SaveSTT(ctx, settings.STT{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Transcribe(ctx, wav(32000, false, false), "en"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("no endpoint: %v; want ErrNotConfigured", err)
	}
}

func TestSpeak(t *testing.T) {
	var reply []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		if r.URL.Path != "/v1/audio/speech" || r.Header.Get("Authorization") != "Bearer k3y" ||
			json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "wrong request", http.StatusBadRequest)
			return
		}
		want := map[string]string{"model": "kokoro", "voice": "bf_emma", "input": "Hello.", "response_format": "wav"}
		for k, v := range want {
			if req[k] != v {
				http.Error(w, k+"="+req[k], http.StatusBadRequest)
				return
			}
		}
		w.Write(reply)
	}))
	defer srv.Close()
	e := newEngine(t, srv.URL)
	ctx := context.Background()

	// A streamed WAV comes back with its sizes fixed.
	reply = wav(16000, true, true)
	got, err := e.Speak(ctx, "en-GB-f", "Hello.")
	if err != nil {
		t.Fatal(err)
	}
	if want := wav(16000, true, false); string(got) != string(want) {
		t.Error("the placeholder sizes weren't fixed")
	}

	for name, r := range map[string][]byte{"MP3": []byte("ID3\x04\x00\x00\x00"), "no audio": wav(0, false, false)} {
		reply = r
		if _, err := e.Speak(ctx, "en-GB-f", "Hello."); err == nil {
			t.Errorf("%s reply: no error", name)
		}
	}
	if _, err := e.Speak(ctx, "en-US-m", "Hello."); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("a voice without a server: %v; want ErrNotConfigured", err)
	}
}

// TestTimeout checks the plain message of a server that doesn't answer in
// time (D118).
func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()
	e := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, _, err := e.post(context.Background(), 50*time.Millisecond, srv.URL, "", "text/plain", nil, 100)
	if err == nil || err.Error() != "no reply within 50ms" {
		t.Errorf("error %v; want no reply within 50ms", err)
	}
}

// TestNoRedirects checks that a redirect from an engine is an error, and
// that the request never reaches the redirect's target (D189).
func TestNoRedirects(t *testing.T) {
	var reached atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	e := newEngine(t, srv.URL)
	ctx := context.Background()
	if _, err := e.Transcribe(ctx, wav(16000, false, false), "en"); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("Transcribe: error %v, want the 307", err)
	}
	if _, err := e.Speak(ctx, "en-GB-f", "Hello."); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("Speak: error %v, want the 307", err)
	}
	if n := reached.Load(); n > 0 {
		t.Errorf("the redirect's target got %d requests", n)
	}
}
