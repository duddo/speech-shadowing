//go:build integration

package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duddo/speech-shadowing/internal/audio"
)

// TestRecordingsDeleted follows T17's acceptance criteria with the real
// ffmpeg: no recording is left on disk after an attempt, also on errors.
func TestRecordingsDeleted(t *testing.T) {
	a, h, stt, _ := newPracticeApp(t)
	a.audio = audio.New(a.settings, a.tmpDir)
	id := practiceExercise(t, a.db, true, "Hello there.")
	path := fmt.Sprintf("/exercises/%d/segments/1/attempts", id)
	learner := startLearner(t, h, id)

	// A WebM take as Chrome sends it: a tone standing in for speech.
	take := filepath.Join(t.TempDir(), "take.webm")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "aevalsrc='if(between(t,0.3,1.8),0.1*sin(2*PI*440*t),0)':s=48000:d=2", "-c:a", "libopus", take).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
	webm, err := os.ReadFile(take)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		take   []byte
		err    error
		status int
	}{
		{"scored", webm, nil, http.StatusOK},
		{"speech-to-text fails", webm, errors.New("down"), http.StatusInternalServerError},
		{"not audio", []byte("not audio"), nil, http.StatusInternalServerError},
	} {
		stt.text, stt.err = "hello there", tt.err
		if rec := send(h, takeRequest(path, string(tt.take), learner)); rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
		if left, _ := os.ReadDir(a.tmpDir); len(left) > 0 {
			t.Errorf("%s: %d files left in tmp", tt.name, len(left))
		}
	}
}
