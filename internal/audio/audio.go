// Package audio processes audio with ffmpeg (ADR 003, D72). It turns TTS
// output and author recordings into reference audio: an MP3 with the
// silence at both ends trimmed and its loudness normalised (D52, D175).
// It also turns learner recordings into what speech-to-text reads
// (FR-SCO-01).
package audio

import (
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

// ErrTooLong is the error for input that lasts longer than the caller's
// max length plus capMargin: ffmpeg stops decoding it there (D187).
var ErrTooLong = errors.New("audio too long")

// The bounds of every decode of input (D187).
const (
	// capMargin is how far past the caller's max length ffmpeg decodes, so
	// that input just over the max is still measured and refused by the
	// caller's own check (D132, D177), and only input past it is cut.
	capMargin = time.Second
	// capTolerance: input whose decoded length is within this of the cap
	// reached it. Resampling may leave the output a few samples short.
	capTolerance = 50 * time.Millisecond
	// formats are the demuxers ffmpeg may use on input: what browsers
	// record (WebM, Ogg, MP4) and what TTS engines send (WAV). Each name
	// matches the demuxer that lists it, e.g. "mov" is "mov,mp4,m4a,...".
	formats = "matroska,ogg,mov,wav"
	// logTail is how much of ffmpeg's log run keeps: its end, where the
	// error and the loudness measures are.
	logTail = 64 << 10
)

// The fixed choices of D175. The silence threshold, the silence kept and
// the loudness are parameters, in the settings.
const (
	sampleRate = 44100 // Hz, of the processing and of the MP3
	bitrate    = 64000 // bits a second, of the MP3
	truePeak   = -1.5  // dBTP: the highest a peak may reach after normalising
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
// only silence is there. It decodes at most longest plus capMargin of src,
// untrimmed, and returns ErrTooLong if src reaches that (D187). Each run of
// ffmpeg has the timeout of external calls (D118).
func (f *FFmpeg) Reference(ctx context.Context, src []byte, synthetic bool, longest time.Duration) ([]byte, time.Duration, error) {
	p := f.settings.Get().Params
	timeout := p.ExternalTimeout()
	limit := longest + capMargin

	// ffmpeg reads the input from a file, not a pipe: an MP4 recording may
	// have its index at the end. The other files take the input's random
	// name.
	in, err := f.tempFile(src)
	if err != nil {
		return nil, 0, err
	}
	whole, pcm, mp3 := in+".whole.pcm", in+".pcm", in+".mp3"
	defer func() {
		for _, name := range []string{in, whole, pcm, mp3} {
			os.Remove(name)
		}
	}()

	// 1. Decode, into raw PCM: 16-bit mono samples, so that the length is
	// in the file's size. Two outputs: the whole input, to tell if it
	// reached the cap, and the input trimmed. Raw PCM has no metadata: none
	// of the input's gets through.
	rate := fmt.Sprint(sampleRate)
	pcmMax := pcmSize(limit, sampleRate)
	args := append(decodeInput(in, limit),
		"-map", "0:a:0", "-af", capFilter(limit),
		"-ac", "1", "-ar", rate, "-fs", fmt.Sprint(pcmMax), "-f", "s16le", whole,
		"-map", "0:a:0", "-af", capFilter(limit)+","+trimFilter(p.SilenceThreshold(), p.SilenceKept()),
		"-ac", "1", "-ar", rate, "-fs", fmt.Sprint(pcmMax), "-f", "s16le", pcm)
	if _, err := run(ctx, timeout, "error", args...); err != nil {
		return nil, 0, err
	}
	wholeSize, err := fileSize(whole, pcmMax)
	if err != nil {
		return nil, 0, err
	}
	if reachedCap(pcmLength(wholeSize, sampleRate), limit) {
		return nil, 0, ErrTooLong
	}
	size, err := fileSize(pcm, pcmMax)
	if err != nil {
		return nil, 0, err
	}
	if size == 0 {
		return nil, 0, ErrNoSpeech
	}
	length := pcmLength(size, sampleRate)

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
	mp3Max := mp3Size(limit)
	args = append(rawInput(pcm), "-af", normalise,
		"-c:a", "libmp3lame", "-b:a", fmt.Sprint(bitrate), "-ac", "1", "-id3v2_version", "3")
	if synthetic {
		args = append(args, "-metadata", "comment="+aiTag)
	}
	if _, err := run(ctx, timeout, "error", append(args, "-fs", fmt.Sprint(mp3Max), "-f", "mp3", mp3)...); err != nil {
		return nil, 0, err
	}
	out, err := readFile(mp3, mp3Max)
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

// Recording turns src, a learner recording as browsers make them
// (WebM/Opus, Ogg/Opus, MP4/AAC), into WAV for speech-to-text (FR-SCO-01).
// The silence at both ends is trimmed as for reference audio; nothing else
// changes. It returns ErrNoSpeech if only silence is there. It decodes at
// most longest plus capMargin of src, and returns ErrTooLong if src reaches that
// (D187). Its files are deleted before it returns, also on errors
// (FR-SCO-02).
func (f *FFmpeg) Recording(ctx context.Context, src []byte, longest time.Duration) (Recording, error) {
	p := f.settings.Get().Params
	limit := longest + capMargin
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
	pcmMax := pcmSize(limit, sttRate)
	args := append(decodeInput(in, limit),
		"-map", "0:a:0", "-af", capFilter(limit),
		"-ac", "1", "-ar", rate, "-fs", fmt.Sprint(pcmMax), "-f", "s16le", whole,
		"-map", "0:a:0", "-af", capFilter(limit)+","+trimFilter(p.SilenceThreshold(), p.SilenceKept()),
		"-ac", "1", "-ar", rate, "-fs", fmt.Sprint(pcmMax), "-f", "s16le", speech)
	if _, err := run(ctx, p.ExternalTimeout(), "error", args...); err != nil {
		return Recording{}, err
	}
	wholeSize, err := fileSize(whole, pcmMax)
	if err != nil {
		return Recording{}, err
	}
	length := pcmLength(wholeSize, sttRate)
	if reachedCap(length, limit) {
		return Recording{}, ErrTooLong
	}
	pcm, err := readFile(speech, pcmMax)
	if err != nil {
		return Recording{}, err
	}
	if len(pcm) == 0 {
		return Recording{}, ErrNoSpeech
	}
	return Recording{
		WAV:    wavFile(pcm, sttRate),
		Length: length,
		Speech: pcmLength(int64(len(pcm)), sttRate),
	}, nil
}

// decodeInput is the arguments to read the input file name, of one of
// formats, decoding at most limit of it (D187). -t stops reading at limit
// by the input's timestamps; capFilter bounds what is decoded whatever the
// timestamps say.
func decodeInput(name string, limit time.Duration) []string {
	return []string{"-format_whitelist", formats, "-protocol_whitelist", "file",
		"-t", fmt.Sprint(limit.Seconds()), "-i", name}
}

// capFilter passes at most limit of audio, counted in samples: it first
// gives each sample the time of its position, so that timestamps in the
// input don't count. It must come first in a filter chain: areverse, in
// trimFilter, holds all it gets in memory.
func capFilter(limit time.Duration) string {
	return fmt.Sprintf("asetpts=N/SR/TB,atrim=end=%g", limit.Seconds())
}

// reachedCap reports whether audio of the decoded length was cut at limit.
func reachedCap(length, limit time.Duration) bool {
	return length >= limit-capTolerance
}

// pcmSize is the most bytes of 16-bit mono PCM at rate that audio of
// length d takes, plus a margin for rounding.
func pcmSize(d time.Duration, rate int) int64 {
	return int64(d.Seconds()*float64(rate))*2 + 4096
}

// mp3Size is the most bytes of an MP3 of length d: twice its size at the
// bitrate, for margin, plus room for the tags.
func mp3Size(d time.Duration) int64 {
	return int64(d.Seconds()*bitrate/8)*2 + 64<<10
}

// fileSize returns the size of the file name, or an error if it is larger
// than most: ffmpeg's -fs is not a hard limit.
func fileSize(name string, most int64) (int64, error) {
	info, err := os.Stat(name)
	if err != nil {
		return 0, err
	}
	if info.Size() > most {
		return 0, fmt.Errorf("ffmpeg: output of %d bytes, more than %d", info.Size(), most)
	}
	return info.Size(), nil
}

// readFile reads the file name, refusing one larger than most bytes.
func readFile(name string, most int64) ([]byte, error) {
	if _, err := fileSize(name, most); err != nil {
		return nil, err
	}
	return os.ReadFile(name)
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
	log := &tail{max: logTail}
	cmd.Stderr = log
	err := cmd.Run()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "", fmt.Errorf("ffmpeg: no result within %v", timeout)
	case err != nil:
		return "", fmt.Errorf("ffmpeg: %w: %s", err, lastLine(log.String()))
	}
	return log.String(), nil
}

// tail keeps the last max bytes written to it, at least: a log of any
// size takes bounded memory.
type tail struct {
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*t.max { // drop the start, now and then
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	if len(t.buf) > t.max {
		return string(t.buf[len(t.buf)-t.max:])
	}
	return string(t.buf)
}

// lastLine returns the last line of text that isn't blank.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
