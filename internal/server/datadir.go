package server

import (
	"fmt"
	"os"
	"path/filepath"
)

// Folders inside the data directory (06.01).
const (
	audioFolder = "audio" // reference audio
	tmpFolder   = "tmp"   // learner recordings and intermediate files (D3)
)

// prepareDataDir creates the audio and tmp folders if missing, readable only
// by the app's user (NFR-SEC-08), and empties tmp: anything there is left
// over from a crash (06.04).
func prepareDataDir(dataDir string) error {
	for _, name := range []string{audioFolder, tmpFolder} {
		if err := os.MkdirAll(filepath.Join(dataDir, name), 0o700); err != nil {
			return fmt.Errorf("create data folder: %w", err)
		}
	}
	tmp := filepath.Join(dataDir, tmpFolder)
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return fmt.Errorf("empty tmp: %w", err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(tmp, e.Name())); err != nil {
			return fmt.Errorf("empty tmp: %w", err)
		}
	}
	return nil
}
