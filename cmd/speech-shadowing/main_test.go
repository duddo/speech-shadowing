package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/settings"
)

func TestAdminLogin(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	adminLogin := func() (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"admin-login", "--data-dir", dir}, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	if code, _, stderr := adminLogin(); code != exitError || !strings.Contains(stderr, "no database") {
		t.Errorf("empty data directory: exit %d, stderr %q", code, stderr)
	}
	db, err := database.Open(filepath.Join(dir, database.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, _, err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := adminLogin(); code != exitError || !strings.Contains(stderr, "setup isn't finished") {
		t.Errorf("before setup: exit %d, stderr %q", code, stderr)
	}

	if _, err := accounts.CreateAdmin(ctx, db, "admin@example.org", time.Now()); err != nil {
		t.Fatal(err)
	}
	// Without the public URL: only the path (D124).
	code, stdout, _ := adminLogin()
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	path := lines[len(lines)-1]
	if code != exitOK || !strings.HasPrefix(path, "/auth/") || !strings.Contains(stdout, "valid for 15 minutes") {
		t.Fatalf("without public URL: exit %d, stdout %q", code, stdout)
	}
	token := strings.TrimPrefix(path, "/auth/")
	if l, err := accounts.CheckLink(ctx, db, token, time.Now()); err != nil || l.Purpose != accounts.PurposeRecovery {
		t.Errorf("the printed link: %+v, err %v; want a recovery link that works", l, err)
	}

	st, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGeneral(ctx, settings.General{PublicURL: "https://shadowing.example.org"}); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := adminLogin(); code != exitOK || !strings.Contains(stdout, "\nhttps://shadowing.example.org/auth/") {
		t.Errorf("with public URL: exit %d, stdout %q", code, stdout)
	}
}
