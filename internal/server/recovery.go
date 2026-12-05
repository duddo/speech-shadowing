package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

// ErrSetupNotFinished is returned by RecoveryLink when there is no admin
// yet.
var ErrSetupNotFinished = errors.New("setup isn't finished: create the admin with the setup path in the server's log first")

// RecoveryLink creates a single-use admin sign-in link, for admin-login
// (FR-ACC-20, D76). It works while the server runs: both use the database
// in the data directory. The link is absolute if the public URL is set,
// else only the path (D124). It also returns how long the link is valid.
func RecoveryLink(ctx context.Context, dataDir string, now time.Time) (link string, validity time.Duration, err error) {
	path := filepath.Join(dataDir, database.FileName)
	// Opening would create an empty database: check first.
	if _, err := os.Stat(path); err != nil {
		return "", 0, fmt.Errorf("no database in %s (%w): pass the server's data directory with --data-dir", dataDir, err)
	}
	db, err := database.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer db.Close()
	// Brings an older database up to this executable's version, as the
	// server does at start; refuses a newer one.
	if _, _, err := database.Migrate(ctx, db); err != nil {
		return "", 0, err
	}
	store, err := settings.Load(ctx, db)
	if err != nil {
		return "", 0, err
	}
	s := store.Get()
	validity = s.Params.RecoveryLinkValidity()
	token, err := accounts.RecoveryLink(ctx, db, now, validity)
	if errors.Is(err, accounts.ErrNoAccount) {
		return "", 0, ErrSetupNotFinished
	}
	if err != nil {
		return "", 0, err
	}
	return s.General.PublicURL + authPath(token), validity, nil
}
