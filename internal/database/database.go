// Package database opens the SQLite database and applies its migrations
// (06.01, ADR 002).
package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/duddo/speech-shadowing/internal/migrations"
)

// FileName is the database file inside the data directory (06.01).
const FileName = "speech-shadowing.db"

// connParams configure every connection the pool opens (NFR-REL-01):
//   - WAL mode, so readers don't block the writer;
//   - foreign keys enforced (06.01);
//   - a busy timeout: a statement waits up to 5 s for another connection's
//     lock instead of failing at once with SQLITE_BUSY;
//   - BEGIN IMMEDIATE: a transaction takes SQLite's single write lock when it
//     starts, waiting there under the busy timeout. Writes are serialised, and
//     a transaction that reads first can't fail later when it writes. So use
//     a transaction only to write.
const connParams = "_busy_timeout=5000&_foreign_keys=1&_journal_mode=WAL&_txlock=immediate"

// Open opens the database at path, creating the file if missing. It doesn't
// apply migrations: see Migrate.
func Open(path string) (*sql.DB, error) {
	if strings.Contains(path, "?") {
		// The driver would take the rest of the path for parameters.
		return nil, fmt.Errorf("database path %q must not contain '?'", path)
	}
	// Create the file readable only by the app's user (NFR-SEC-08). SQLite
	// gives the -wal and -shm files the same permissions. An empty file is an
	// empty database.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	f.Close()
	db, err := sql.Open("sqlite", path+"?"+connParams)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	return db, nil
}

// Migrate applies the pending migrations in one transaction and returns the
// schema version before and after. The version is kept in PRAGMA
// user_version: it is the number of the last migration applied (06.01).
func Migrate(ctx context.Context, db *sql.DB) (from, to int, err error) {
	return migrate(ctx, db, migrations.FS)
}

func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) (from, to int, err error) {
	files, err := migrationFiles(fsys)
	if err != nil {
		return 0, 0, err
	}
	// The version is read inside the write transaction, so a second process
	// starting at the same time (e.g. admin-login) waits, then sees it.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("migrate: %w", err)
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&from); err != nil {
		return 0, 0, fmt.Errorf("migrate: read version: %w", err)
	}
	to = len(files)
	switch {
	case from > to:
		return from, from, fmt.Errorf("database schema version %d is newer than this executable's (%d)", from, to)
	case from == to:
		return from, to, nil
	}
	for _, name := range files[from:] {
		script, err := fs.ReadFile(fsys, name)
		if err != nil {
			return from, from, err
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return from, from, fmt.Errorf("migration %s: %w", name, err)
		}
	}
	// PRAGMA doesn't take parameters; to is a plain int.
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(to)); err != nil {
		return from, from, fmt.Errorf("migrate: set version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return from, from, fmt.Errorf("migrate: %w", err)
	}
	return from, to, nil
}

// migrationFiles returns the migration file names in order: files[0] is
// migration 1. Names start with their number and '_', e.g. 001_v1_schema.sql,
// and the numbers must run from 1 with no gaps.
func migrationFiles(fsys fs.FS) ([]string, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	files := make([]string, len(names))
	for _, name := range names {
		prefix, _, _ := strings.Cut(name, "_")
		n, err := strconv.Atoi(prefix)
		// n in 1..len(names), each used once: so every number is there.
		if err != nil || n < 1 || n > len(names) || files[n-1] != "" {
			return nil, fmt.Errorf("migration %s: names must start with a unique number from 1 to %d, then '_'", name, len(names))
		}
		files[n-1] = name
	}
	return files, nil
}
