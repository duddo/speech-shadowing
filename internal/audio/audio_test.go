package audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// The test audio: quiet noise throughout, and a tone from 0.5 s to 2.5 s,
// standing in for speech. The tone is at -30 dBFS, far from the loudness
// of reference audio; the noise is at -66 dBFS, below the silence
// threshold.
// roomy is a max length far above the test audio's 3.2 s.
const roomy = 30 * time.Second

const (
	speech  = "if(between(t,0.5,2.5),0.03*sin(2*PI*440*t),0)+0.0005*(2*random(0)-1)"
	silence = "0.0005*(2*random(0)-1)"
)

// TestReference checks the acceptance criteria of T13: TTS output and a
// browser recording become trimmed, normalised MP3s with the right
// length, and only TTS output carries the tag.
func TestReference(t *testing.T) {
	f := newFFmpeg(t)
	// The tone, plus the silence kept at each end.
	want := 2*time.Second + 2*settings.DefaultParams().SilenceKept()
	for _, c := range []struct {
		name      string
		codec     []string // how the input is encoded
		synthetic bool
	}{
		{"TTS output, WAV", []string{"-c:a", "pcm_s16le", "-ar", "24000", "-f", "wav"}, true},
		{"Chrome or Firefox recording, WebM/Opus", []string{"-c:a", "libopus", "-f", "webm"}, false},
		{"Safari recording, MP4/AAC", []string{"-c:a", "aac", "-f", "mp4"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			mp3, length, err := f.Reference(context.Background(), sample(t, speech, c.codec...), c.synthetic, roomy)
			if err != nil {
				t.Fatal(err)
			}
			if !near(length, want) {
				t.Errorf("length %v, want %v", length, want)
			}
			name := filepath.Join(t.TempDir(), "out.mp3")
			if err := os.WriteFile(name, mp3, 0o600); err != nil {
				t.Fatal(err)
			}
			if d := decodedLength(t, name); !near(d, length) {
				t.Errorf("the MP3 lasts %v, want the length returned, %v", d, length)
			}
			if lufs, want := loudnessOf(t, name), settings.DefaultParams().Loudness(); lufs < want-1 || lufs > want+1 {
				t.Errorf("loudness %v LUFS, want %v", lufs, want)
			}
			tags := ffmpegOut(t, "-i", name, "-f", "ffmetadata", "-")
			if got := strings.Contains(tags, "\ncomment="+aiTag+"\n"); got != c.synthetic {
				t.Errorf("AI-generated tag: %v, want %v; tags:\n%s", got, c.synthetic, tags)
			}
		})
	}
}

func TestReferenceSilence(t *testing.T) {
	f := newFFmpeg(t)
	_, _, err := f.Reference(context.Background(), sample(t, silence, "-c:a", "libopus", "-f", "webm"), false, roomy)
	if !errors.Is(err, ErrNoSpeech) {
		t.Errorf("silence: error %v, want ErrNoSpeech", err)
	}
}

func TestReferenceNotAudio(t *testing.T) {
	f := newFFmpeg(t)
	_, _, err := f.Reference(context.Background(), []byte("not audio"), false, roomy)
	if err == nil || errors.Is(err, ErrNoSpeech) {
		t.Errorf("not audio: error %v, want ffmpeg's", err)
	}
	if left, _ := os.ReadDir(f.tmpDir); len(left) > 0 {
		t.Errorf("tmp: %d files left", len(left))
	}
}

// TestRecording checks that a learner recording becomes WAV for
// speech-to-text, with its whole length and its speech's, and that no file
// is left in tmp, also on errors (FR-SCO-02, T17's acceptance criteria).
func TestRecording(t *testing.T) {
	f := newFFmpeg(t)
	speechWant := 2*time.Second + 2*settings.DefaultParams().SilenceKept()
	for _, c := range []struct {
		name  string
		codec []string
	}{
		{"Chrome or Firefox, WebM/Opus", []string{"-c:a", "libopus", "-f", "webm"}},
		{"Firefox, Ogg/Opus", []string{"-c:a", "libopus", "-f", "ogg"}},
		{"Safari, MP4/AAC", []string{"-c:a", "aac", "-f", "mp4"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, err := f.Recording(context.Background(), sample(t, speech, c.codec...), roomy)
			if err != nil {
				t.Fatal(err)
			}
			if !near(rec.Length, 3200*time.Millisecond) || !near(rec.Speech, speechWant) {
				t.Errorf("length %v, speech %v; want 3.2s, %v", rec.Length, rec.Speech, speechWant)
			}
			name := filepath.Join(t.TempDir(), "out.wav")
			if err := os.WriteFile(name, rec.WAV, 0o600); err != nil {
				t.Fatal(err)
			}
			if d := decodedLength(t, name); !near(d, rec.Speech) {
				t.Errorf("the WAV lasts %v, want %v", d, rec.Speech)
			}
			assertEmpty(t, f.tmpDir)
		})
	}
	t.Run("silence", func(t *testing.T) {
		if _, err := f.Recording(context.Background(), sample(t, silence, "-c:a", "libopus", "-f", "webm"), roomy); !errors.Is(err, ErrNoSpeech) {
			t.Errorf("error %v, want ErrNoSpeech", err)
		}
		assertEmpty(t, f.tmpDir)
	})
	t.Run("not audio", func(t *testing.T) {
		if _, err := f.Recording(context.Background(), []byte("not audio"), roomy); err == nil || errors.Is(err, ErrNoSpeech) {
			t.Errorf("error %v, want ffmpeg's", err)
		}
		assertEmpty(t, f.tmpDir)
	})
}

// TestCap checks the bounds of D187: input up to the max length plus
// capMargin is decoded whole; input that goes past it is refused, however
// small the file, and no file is left in tmp.
func TestCap(t *testing.T) {
	f := newFFmpeg(t)
	ctx := context.Background()
	// 10 minutes of tone, in a file of a few hundred kB.
	long := encode(t, "-f", "lavfi", "-i", "sine=d=600", "-c:a", "libopus", "-b:a", "6k", "-f", "webm")
	short := sample(t, speech, "-c:a", "libopus", "-f", "webm") // 3.2 s

	t.Run("Recording, past the cap", func(t *testing.T) {
		if _, err := f.Recording(ctx, long, 5*time.Second); !errors.Is(err, ErrTooLong) {
			t.Errorf("error %v, want ErrTooLong", err)
		}
		assertEmpty(t, f.tmpDir)
	})
	t.Run("Recording, over the max but within the margin", func(t *testing.T) {
		// 3.2 s with a max of 3 s: decoded whole, for the caller to refuse.
		rec, err := f.Recording(ctx, short, 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if !near(rec.Length, 3200*time.Millisecond) {
			t.Errorf("length %v, want 3.2s", rec.Length)
		}
	})
	for _, synthetic := range []bool{false, true} {
		t.Run(fmt.Sprintf("Reference, synthetic %v, past the cap", synthetic), func(t *testing.T) {
			if _, _, err := f.Reference(ctx, long, synthetic, 5*time.Second); !errors.Is(err, ErrTooLong) {
				t.Errorf("error %v, want ErrTooLong", err)
			}
			assertEmpty(t, f.tmpDir)
		})
	}
	t.Run("Reference, untrimmed input past the cap", func(t *testing.T) {
		// 2.2 s of tone once trimmed, but 3.2 s in all, with a max of 2 s:
		// the cap is on the untrimmed input.
		if _, _, err := f.Reference(ctx, short, false, 2*time.Second); !errors.Is(err, ErrTooLong) {
			t.Errorf("error %v, want ErrTooLong", err)
		}
	})
}

// TestFormats checks that ffmpeg reads only the formats of D187, and only
// local files.
func TestFormats(t *testing.T) {
	f := newFFmpeg(t)
	ctx := context.Background()
	for name, src := range map[string][]byte{
		"FLAC":         sample(t, speech, "-c:a", "flac", "-f", "flac"),
		"HLS playlist": []byte("#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\nfile:///etc/hosts\n#EXT-X-ENDLIST\n"),
		"concat list":  []byte("ffconcat version 1.0\nfile /etc/hosts\n"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.Recording(ctx, src, roomy)
			if err == nil || errors.Is(err, ErrNoSpeech) || errors.Is(err, ErrTooLong) {
				t.Errorf("Recording: error %v, want ffmpeg's", err)
			}
			_, _, err = f.Reference(ctx, src, false, roomy)
			if err == nil || errors.Is(err, ErrNoSpeech) || errors.Is(err, ErrTooLong) {
				t.Errorf("Reference: error %v, want ffmpeg's", err)
			}
			assertEmpty(t, f.tmpDir)
		})
	}
}

// TestTail checks that run keeps the end of a long log, in bounded memory.
func TestTail(t *testing.T) {
	log := &tail{max: 10}
	var all strings.Builder
	for i := range 100 {
		line := fmt.Sprintf("line %d\n", i)
		log.Write([]byte(line))
		all.WriteString(line)
		if len(log.buf) > 2*log.max+len(line) {
			t.Fatalf("after %d lines, %d bytes kept", i+1, len(log.buf))
		}
	}
	if got, want := log.String(), all.String()[all.Len()-10:]; got != want {
		t.Errorf("tail %q, want %q", got, want)
	}
}

// near reports whether two lengths are within 50 ms of each other.
func near(got, want time.Duration) bool {
	d := got - want
	return d > -50*time.Millisecond && d < 50*time.Millisecond
}

// assertEmpty fails the test if dir has files.
func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("%s: %d files left", dir, len(left))
	}
}

// newFFmpeg returns a processor with the default settings. It skips the
// test if ffmpeg isn't installed; CI installs it.
func newFFmpeg(t *testing.T) *FFmpeg {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't installed")
	}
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
	return New(store, t.TempDir())
}

// sample returns 3.2 s of audio of the expression expr, mono at 48 kHz,
// encoded with the given ffmpeg arguments.
func sample(t *testing.T, expr string, codec ...string) []byte {
	t.Helper()
	return encode(t, append([]string{"-f", "lavfi", "-i", "aevalsrc='" + expr + "':s=48000:d=3.2"}, codec...)...)
}

// encode returns the file ffmpeg writes with the given arguments.
func encode(t *testing.T, args ...string) []byte {
	t.Helper()
	name := filepath.Join(t.TempDir(), "sample")
	ffmpegOut(t, append(args, name)...)
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// decodedLength returns the length of an audio file, decoded.
func decodedLength(t *testing.T, name string) time.Duration {
	t.Helper()
	pcm := ffmpegOut(t, "-i", name, "-ac", "1", "-ar", strconv.Itoa(sampleRate), "-f", "s16le", "-")
	return pcmLength(int64(len(pcm)), sampleRate)
}

// loudnessOf returns the integrated loudness of an audio file, in LUFS.
func loudnessOf(t *testing.T, name string) float64 {
	t.Helper()
	pcm := filepath.Join(t.TempDir(), "decoded.pcm")
	ffmpegOut(t, "-i", name, "-ac", "1", "-ar", strconv.Itoa(sampleRate), "-f", "s16le", pcm)
	m, err := measure(context.Background(), time.Minute, pcm, settings.DefaultParams().Loudness())
	if err != nil {
		t.Fatal(err)
	}
	lufs, err := strconv.ParseFloat(m.I, 64)
	if err != nil {
		t.Fatal(err)
	}
	return lufs
}

// ffmpegOut runs ffmpeg and returns what it wrote to its standard output.
func ffmpegOut(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("ffmpeg %v: %v: %s", args, err, exit.Stderr)
		}
		t.Fatal(err)
	}
	return string(out)
}
