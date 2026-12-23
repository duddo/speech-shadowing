//go:build engines

package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
)

// TestPracticeWithEngines runs the whole practice loop with nothing faked
// but the browser (D210, T26): the executable, ffmpeg, and the engines of
// deploy/engines/compose.yaml, which must be running. The voice of the
// speech engine, sent back as the learner's take, must be understood.
//
// STT_ENDPOINT and TTS_ENDPOINT point it at engines elsewhere.
func TestPracticeWithEngines(t *testing.T) {
	const text = "The quick brown fox jumps over the lazy dog."
	// The transcript may vary a little with each build of the engines: one
	// wrong word of the nine passes, two don't.
	const minScore = 0.85

	dataDir := t.TempDir()
	app := startApp(t, dataDir)

	// Setup, and the engines' settings.
	app.post("/setup/"+app.setupSecret, url.Values{"email": {"admin@example.org"}})
	app.post("/admin/settings/stt", url.Values{
		"stt_endpoint": {cmp.Or(os.Getenv("STT_ENDPOINT"), "http://127.0.0.1:8000")},
		"stt_model":    {"small.en"},
	})
	app.post("/admin/settings/tts", url.Values{
		"en-GB-f.endpoint": {cmp.Or(os.Getenv("TTS_ENDPOINT"), "http://127.0.0.1:9000")},
		"en-GB-f.model":    {"kokoro"},
		"en-GB-f.voice_id": {"bf_emma"},
	})

	// An exercise with one segment, spoken by the engine.
	author := app.post("/author/exercises", url.Values{"title": {"Real engines"}, "voice": {"en-GB-f"}})
	app.post(author+"/segments", url.Values{"text": {text}})
	audioPath := app.waitAudio(author)
	app.post(author+"/publish", nil)

	// The voice comes back as Chrome would record it.
	voice := app.get(audioPath)
	take := webm(t, voice)
	practice := strings.TrimPrefix(author, "/author")
	app.post(practice+"/start", nil)
	result := app.sendTake(practice+"/segments/1/attempts", take)
	if !strings.Contains(result, "take-result") {
		t.Errorf("the reply to the take isn't a result:\n%s", result)
	}

	app.stop()

	// The attempt is stored, with a high score.
	db, err := database.Open(filepath.Join(dataDir, database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	var score float64
	if err := db.QueryRow("SELECT count(*), coalesce(max(score), 0) FROM attempts").Scan(&n, &score); err != nil {
		t.Fatal(err)
	}
	t.Logf("score %.2f", score)
	if n != 1 || score < minScore {
		t.Errorf("%d attempts, score %.2f; want 1, at least %.2f. The result:\n%s", n, score, minScore, result)
	}

	// The only audio on disk is the reference, not the take (FR-SCO-02).
	var files []string
	err = filepath.WalkDir(dataDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), database.FileName) {
			rel, _ := filepath.Rel(dataDir, p)
			files = append(files, "/"+filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != audioPath {
		t.Errorf("files left in the data directory: %v; want only %s", files, audioPath)
	}
}

// testApp is the running executable, and a browser's cookies.
type testApp struct {
	t           *testing.T
	cmd         *exec.Cmd
	exited      chan error
	base        string // http://127.0.0.1:<port>
	setupSecret string
	cookies     map[string]string
}

// startApp builds the executable and starts it on a free port. The log
// goes to the test's output, and gives the port and the setup secret.
func startApp(t *testing.T, dataDir string) *testApp {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "speech-shadowing")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	a := &testApp{t: t, exited: make(chan error, 1), cookies: map[string]string{},
		cmd: exec.Command(exe, "serve", "--addr", "127.0.0.1:0", "--data-dir", dataDir)}
	a.cmd.Stderr = os.Stderr
	stdout, err := a.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.cmd.Process.Kill() }) // no effect after stop

	type started struct{ secret, addr string }
	ready := make(chan started, 1)
	go func() {
		setup, listening := regexp.MustCompile(`path=/setup/(\S+)`), regexp.MustCompile(`msg=listening addr=(\S+)`)
		var s started
		for lines := bufio.NewScanner(stdout); lines.Scan(); {
			os.Stdout.WriteString(lines.Text() + "\n")
			if m := setup.FindStringSubmatch(lines.Text()); m != nil {
				s.secret = m[1]
			}
			if m := listening.FindStringSubmatch(lines.Text()); m != nil {
				s.addr = m[1]
				ready <- s
			}
		}
		a.exited <- a.cmd.Wait() // only once all the output is read
	}()
	select {
	case s := <-ready:
		a.base, a.setupSecret = "http://"+s.addr, s.secret
	case err := <-a.exited:
		t.Fatalf("the app stopped at start: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the app didn't start in 30 s")
	}
	return a
}

// stop asks the app to stop, as systemd does, and checks that it does so
// cleanly (D89).
func (a *testApp) stop() {
	a.t.Helper()
	if err := a.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		a.t.Fatal(err)
	}
	select {
	case err := <-a.exited:
		if err != nil {
			a.t.Errorf("the app didn't stop cleanly: %v", err)
		}
	case <-time.After(40 * time.Second): // the app's own limit is 30 s
		a.t.Fatal("the app didn't stop")
	}
}

// send sends a request as a browser on the site does, and returns the
// reply and its body. It keeps the cookies by hand: they are Secure, and a
// cookie jar wouldn't send them over plain HTTP.
func (a *testApp) send(method, path, contentType string, body io.Reader) (*http.Response, string) {
	a.t.Helper()
	// Longer than the app's limit for a call to an engine (D118).
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, body)
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range a.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	res, err := http.DefaultTransport.RoundTrip(req) // follows no redirect
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	for _, c := range res.Cookies() {
		a.cookies[c.Name] = c.Value
	}
	return res, string(b)
}

func (a *testApp) get(path string) string {
	a.t.Helper()
	res, body := a.send(http.MethodGet, path, "", nil)
	if res.StatusCode != http.StatusOK {
		a.t.Fatalf("GET %s: %s\n%s", path, res.Status, body)
	}
	return body
}

// post submits a form, which must succeed, and returns the path it
// redirects to.
func (a *testApp) post(path string, form url.Values) string {
	a.t.Helper()
	res, body := a.send(http.MethodPost, path, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if res.StatusCode != http.StatusSeeOther {
		a.t.Fatalf("POST %s: %s, want a redirect\n%s", path, res.Status, body)
	}
	return res.Header.Get("Location")
}

// sendTake sends a learner's recording and returns the result shown.
func (a *testApp) sendTake(path string, take []byte) string {
	a.t.Helper()
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	fw, err := mw.CreateFormFile("audio", "recording")
	if err != nil {
		a.t.Fatal(err)
	}
	fw.Write(take)
	mw.Close()
	res, body := a.send(http.MethodPost, path, mw.FormDataContentType(), &form)
	if res.StatusCode != http.StatusOK {
		a.t.Fatalf("POST %s: %s\n%s", path, res.Status, body)
	}
	return body
}

// waitAudio waits for the exercise's only segment to have its voice, and
// returns the audio's path.
func (a *testApp) waitAudio(exercise string) string {
	a.t.Helper()
	ready := regexp.MustCompile(`<audio [^>]*src="(/audio/[^"]+)"`)
	failed := regexp.MustCompile(`(?s)<p class="segment-status" role="alert">.*?</p>`)
	// Room for the first call, the slowest, and the automatic retries.
	for deadline := time.Now().Add(4 * time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
		page := a.get(exercise)
		if m := ready.FindStringSubmatch(page); m != nil {
			return m[1]
		}
		if m := failed.FindString(page); m != "" {
			a.t.Fatalf("the voice failed: %s", m)
		}
	}
	a.t.Fatal("no voice after 4 minutes")
	return ""
}

// webm converts audio to WebM/Opus, what Chrome records.
func webm(t *testing.T, audio string) []byte {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", "pipe:0", "-c:a", "libopus", "-f", "webm", "pipe:1")
	cmd.Stdin = strings.NewReader(audio)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, stderr.String())
	}
	return out
}
