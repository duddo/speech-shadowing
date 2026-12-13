// Package audio processes audio with ffmpeg (ADR 003, D72). It turns TTS
// output and author recordings into reference audio: an MP3 with the
// silence at both ends trimmed and its loudness normalised (D52, D175).
// It also turns learner recordings into what speech-to-text reads
// (FR-SCO-01).
package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/settings"
)

// ErrNoSpeech is the error for audio with nothing left once the silence is
// trimmed (D110).
var ErrNoSpeech = errors.New("no speech: only silence")

// The fixed choices of D175. The silence threshold, the silence kept and
// the loudness are parameters, in the settings.
const (
	sampleRate = 44100 // Hz, of the processing and of the MP3
	bitrate    = "64k"
	truePeak   = -1.5 // dBTP: the highest a peak may reach after normalising
	// maxLRA is the loudness range, in LU, that normalising lets through.
	// loudnorm keeps a plain gain only if the audio's range is within it:
	// 20, the most every ffmpeg version takes, so that speech keeps it.
	maxLRA = 20
	aiTag  = "AI-generated" // the ID3 comment of synthetic audio (D154)
	// sttRate is the sample rate of audio for speech-to-text: 16 kHz, what
	// whisper-style models work at.
	sttRate = 16000
)

// FFmpeg processes audio by running ffmpeg, from the PATH. Each call reads
// the current settings.
type FFmpeg struct {
	settings *settings.Store
	tmpDir   string
}

// New returns the processor. Its temporary files go in tmpDir, the data
// directory's tmp (NFR-SEC-07).
func New(store *settings.Store, tmpDir string) *FFmpeg {
	return &FFmpeg{settings: store, tmpDir: tmpDir}
}

// Reference turns src, audio in any format ffmpeg reads (TTS output as WAV,
// a browser recording as WebM/Opus or MP4/AAC), into reference audio
// (FR-AUT-13): the silence at both ends trimmed, the loudness normalised,
// encoded as MP3. Synthetic audio, TTS output, carries the "AI-generated"
// tag (D154). Reference returns the MP3 and its length, or ErrNoSpeech if
// only silence is there. Each run of ffmpeg has the timeout of external
// calls (D118).
func (f *FFmpeg) Reference(ctx context.Context, src []byte, synthetic bool) ([]byte, time.Duration, error) {
	p := f.settings.Get().Params
	timeout := p.ExternalTimeout()

	// ffmpeg reads the input from a file, not a pipe: an MP4 recording may
	// have its index at the end. The other files take the input's random
	// name.
	in, err := f.tempFile(src)
	if err != nil {
		return nil, 0, err
	}
	pcm, mp3 := in+".pcm", in+".mp3"
	defer func() {
		for _, name := range []string{in, pcm, mp3} {
			os.Remove(name)
		}
	}()

	// 1. Decode and trim, into raw PCM: 16-bit mono samples, so that the
	// length is in the file's size. Raw PCM has no metadata: none of the
	// input's gets through.
	if _, err := run(ctx, timeout, "error", "-i", in, "-map", "0:a:0",
		"-af", trimFilter(p.SilenceThreshold(), p.SilenceKept()),
		"-ac", "1", "-ar", fmt.Sprint(sampleRate), "-f", "s16le", pcm); err != nil {
		return nil, 0, err
	}
	info, err := os.Stat(pcm)
	if err != nil {
		return nil, 0, err
	}
	if info.Size() == 0 {
		return nil, 0, ErrNoSpeech
	}
	length := time.Duration(info.Size()/2) * time.Second / sampleRate

	// 2. Measure the loudness, for the second pass of loudnorm.
	m, err := measure(ctx, timeout, pcm, p.Loudness())
	if err != nil {
		return nil, 0, err
	}
	if m.I == "-inf" { // what is left is too quiet to measure: no speech
		return nil, 0, ErrNoSpeech
	}

	// 3. Normalise and encode. loudnorm works at 192 kHz: resample after.
	normalise := loudnorm(p.Loudness()) + fmt.Sprintf(
		":measured_I=%s:measured_TP=%s:measured_LRA=%s:measured_thresh=%s:offset=%s:linear=true",
		m.I, m.TP, m.LRA, m.Thresh, m.Offset) + fmt.Sprintf(",aresample=%d", sampleRate)
	args := append(rawInput(pcm), "-af", normalise,
		"-c:a", "libmp3lame", "-b:a", bitrate, "-ac", "1", "-id3v2_version", "3")
	if synthetic {
		args = append(args, "-metadata", "comment="+aiTag)
	}
	if _, err := run(ctx, timeout, "error", append(args, "-f", "mp3", mp3)...); err != nil {
		return nil, 0, err
	}
	out, err := os.ReadFile(mp3)
	if err != nil {
		return nil, 0, err
	}
	return out, length, nil
}

// Recording is a learner recording made ready for speech-to-text.
type Recording struct {
	WAV    []byte        // the speech: 16 kHz, 16-bit mono WAV, the silence at both ends trimmed
	Length time.Duration // the whole recording's length
	Speech time.Duration // its length once the silence is trimmed (D132)
}

// Recording turns src, a learner recording in any format ffmpeg reads
// (WebM/Opus, MP4/AAC), into WAV for speech-to-text (FR-SCO-01). The silence
// at both ends is trimmed as for reference audio; nothing else changes. It
// returns ErrNoSpeech if only silence is there. Its files are deleted before
// it returns, also on errors (FR-SCO-02).
func (f *FFmpeg) Recording(ctx context.Context, src []byte) (Recording, error) {
	p := f.settings.Get().Params
	in, err := f.tempFile(src)
	if err != nil {
		return Recording{}, err
	}
	whole, speech := in+".pcm", in+".speech.pcm"
	defer func() {
		for _, name := range []string{in, whole, speech} {
			os.Remove(name)
		}
	}()

	// One run, two outputs, as raw PCM so that the lengths are in the
	// sizes: the whole recording, and the speech, trimmed. Raw PCM has no
	// metadata: none of the browser's gets through.
	rate := fmt.Sprint(sttRate)
	if _, err := run(ctx, p.ExternalTimeout(), "error", "-i", in,
		"-map", "0:a:0", "-ac", "1", "-ar", rate, "-f", "s16le", whole,
		"-map", "0:a:0", "-af", trimFilter(p.SilenceThreshold(), p.SilenceKept()),
		"-ac", "1", "-ar", rate, "-f", "s16le", speech); err != nil {
		return Recording{}, err
	}
	info, err := os.Stat(whole)
	if err != nil {
		return Recording{}, err
	}
	pcm, err := os.ReadFile(speech)
	if err != nil {
		return Recording{}, err
	}
	if len(pcm) == 0 {
		return Recording{}, ErrNoSpeech
	}
	return Recording{
		WAV:    wavFile(pcm, sttRate),
		Length: pcmLength(info.Size(), sttRate),
		Speech: pcmLength(int64(len(pcm)), sttRate),
	}, nil
}

// pcmLength is the length of size bytes of 16-bit mono PCM.
func pcmLength(size int64, rate int) time.Duration {
	return time.Duration(size/2) * time.Second / time.Duration(rate)
}

// wavFile wraps 16-bit mono PCM in the 44-byte header of a WAV file.
func wavFile(pcm []byte, rate int) []byte {
	le := binary.LittleEndian
	b := make([]byte, 0, 44+len(pcm))
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, uint32(36+len(pcm)))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16) // size of the format chunk
	b = le.AppendUint16(b, 1)  // PCM
	b = le.AppendUint16(b, 1)  // mono
	b = le.AppendUint32(b, uint32(rate))
	b = le.AppendUint32(b, uint32(rate*2)) // bytes a second
	b = le.AppendUint16(b, 2)              // bytes a sample
	b = le.AppendUint16(b, 16)             // bits a sample
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(len(pcm)))
	return append(b, pcm...)
}

// tempFile writes b to a new file with a random name in the tmp folder.
func (f *FFmpeg) tempFile(b []byte) (string, error) {
	file, err := os.CreateTemp(f.tmpDir, "audio-*")
	if err != nil {
		return "", err
	}
	_, err = file.Write(b)
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// trimFilter trims the silence, audio below threshold dBFS, at the start;
// then at the end, by doing the same on the audio reversed. It keeps up to
// kept of the silence at each end.
func trimFilter(threshold float64, kept time.Duration) string {
	start := fmt.Sprintf("silenceremove=start_periods=1:start_threshold=%gdB:start_silence=%g",
		threshold, kept.Seconds())
	return start + ",areverse," + start + ",areverse"
}

// loudnorm is the loudnorm filter for a target loudness in LUFS, without
// the measures of a second pass.
func loudnorm(lufs float64) string {
	return fmt.Sprintf("loudnorm=I=%g:TP=%g:LRA=%d", lufs, truePeak, maxLRA)
}

// rawInput is the arguments to read a file of raw PCM written by step 1
// of Reference.
func rawInput(name string) []string {
	return []string{"-f", "s16le", "-ar", fmt.Sprint(sampleRate), "-ac", "1", "-i", name}
}

// measures is what the first pass of loudnorm prints, the values as
// strings: they may be "-inf".
type measures struct {
	I      string `json:"input_i"`
	TP     string `json:"input_tp"`
	LRA    string `json:"input_lra"`
	Thresh string `json:"input_thresh"`
	Offset string `json:"target_offset"`
}

// measure runs the first pass of loudnorm on a raw PCM file. loudnorm
// prints its measures as JSON at the end of ffmpeg's log, at the level
// "info".
func measure(ctx context.Context, timeout time.Duration, pcm string, lufs float64) (measures, error) {
	var m measures
	log, err := run(ctx, timeout, "info", append(rawInput(pcm),
		"-af", loudnorm(lufs)+":print_format=json", "-f", "null", "-")...)
	if err != nil {
		return m, err
	}
	start, end := strings.LastIndex(log, "{"), strings.LastIndex(log, "}")
	if start < 0 || end < start {
		return m, fmt.Errorf("ffmpeg: no loudness measures in its log")
	}
	if err := json.Unmarshal([]byte(log[start:end+1]), &m); err != nil {
		return m, fmt.Errorf("ffmpeg: loudness measures: %w", err)
	}
	return m, nil
}

// run runs ffmpeg with args, logging at level, within timeout. It returns
// ffmpeg's log; on failure, its last line is in the error.
func run(ctx context.Context, timeout time.Duration, level string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args = append([]string{"-nostdin", "-hide_banner", "-nostats", "-y", "-v", level}, args...)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var log bytes.Buffer
	cmd.Stderr = &log
	err := cmd.Run()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "", fmt.Errorf("ffmpeg: no result within %v", timeout)
	case err != nil:
		return "", fmt.Errorf("ffmpeg: %w: %s", err, lastLine(log.String()))
	}
	return log.String(), nil
}

// lastLine returns the last line of text that isn't blank.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
