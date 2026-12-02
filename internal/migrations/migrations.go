// Package migrations holds the database migrations: numbered SQL files,
// embedded in the executable (06.01, D136).
//
// File names are NNN_description.sql, numbered from 1 with no gaps. A
// migration is never changed once released; a schema change is a new file.
// Migrations run inside one transaction with foreign keys on, and SQLite
// can't turn foreign keys off inside a transaction: a migration that rebuilds
// a table needs database.Migrate changed first, or dropping the old table
// fires its ON DELETE actions.
package migrations

import "embed"

// FS holds the migration files.
//
//go:embed *.sql
var FS embed.FS
