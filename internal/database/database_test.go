package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/duddo/speech-shadowing/internal/migrations"
)

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// A new database gets the full schema; opening it again applies nothing.
func TestMigrate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	files, err := migrationFiles(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	latest := len(files)

	db := open(t, path)
	from, to, err := Migrate(ctx, db)
	if err != nil || from != 0 || to != latest {
		t.Fatalf("first Migrate: %d → %d, err %v; want 0 → %d", from, to, err, latest)
	}
	var tables []string
	rows, err := db.Query("SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"account_sessions", "accounts", "attempts", "exercises", "learners", "segments", "settings", "sign_in_links"}
	if !slices.Equal(tables, want) {
		t.Errorf("tables %v, want %v", tables, want)
	}
	db.Close()

	db = open(t, path)
	from, to, err = Migrate(ctx, db)
	if err != nil || from != latest || to != latest {
		t.Errorf("second Migrate: %d → %d, err %v; want %d → %d", from, to, err, latest, latest)
	}
}

func TestConnectionSettings(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), FileName))
	db.SetMaxIdleConns(0) // every query gets a new connection
	for pragma, want := range map[string]string{
		"journal_mode": "wal",
		"foreign_keys": "1",
		"busy_timeout": "5000",
	} {
		var got string
		if err := db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Errorf("PRAGMA %s = %q, err %v; want %q", pragma, got, err, want)
		}
	}
}

func TestMigrateNewerDatabase(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), FileName))
	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Migrate(context.Background(), db); err == nil {
		t.Error("Migrate on a newer database: no error")
	}
}

func TestMigrationFiles(t *testing.T) {
	tests := []struct {
		names []string
		want  []string // nil: an error
	}{
		{[]string{"002_b.sql", "001_a.sql", "notes.txt"}, []string{"001_a.sql", "002_b.sql"}},
		{[]string{"010_j.sql", "1_a.sql", "02_b.sql", "3_c.sql", "4_d.sql", "5_e.sql", "6_f.sql", "7_g.sql", "8_h.sql", "9_i.sql"},
			[]string{"1_a.sql", "02_b.sql", "3_c.sql", "4_d.sql", "5_e.sql", "6_f.sql", "7_g.sql", "8_h.sql", "9_i.sql", "010_j.sql"}},
		{[]string{"001_a.sql", "003_c.sql"}, nil},  // a gap
		{[]string{"001_a.sql", "001_b.sql"}, nil},  // a duplicate
		{[]string{"001_a.sql", "schema.sql"}, nil}, // no number
		{[]string{"000_a.sql"}, nil},               // starts at 0
	}
	for _, tt := range tests {
		fsys := fstest.MapFS{}
		for _, name := range tt.names {
			fsys[name] = &fstest.MapFile{}
		}
		got, err := migrationFiles(fsys)
		if tt.want == nil {
			if err == nil {
				t.Errorf("%v: got %v, want an error", tt.names, got)
			}
		} else if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%v: got %v, err %v; want %v", tt.names, got, err, tt.want)
		}
	}
}
