// Package accounts holds the author and admin accounts, their sessions and
// their sign-in links (04.07 ACC). Accounts are separate from learners
// (FR-ACC-02).
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/mail"
	"time"
)

// Roles (FR-ACC-01).
const (
	RoleAuthor = "author"
	RoleAdmin  = "admin"
)

// renewEvery is how often a session in use is renewed. Renewing on every
// request would write to the database on every request; once an hour moves
// the expiry by at most an hour.
const renewEvery = time.Hour

// MaxEmailLength is the longest email address accepted: 254 characters, the
// limit of an address in SMTP (RFC 5321).
const MaxEmailLength = 254

var (
	// ErrAdminExists is returned by CreateAdmin when there is an admin
	// already: setup is finished (FR-ACC-14, D127).
	ErrAdminExists = errors.New("an admin account exists already")
	// ErrNoSession is returned by SessionAccount when the token names no
	// session, the session has expired or the account isn't active.
	ErrNoSession = errors.New("no valid session")
)

// DBTX is what the functions need: a *sql.DB, or a *sql.Tx to group several
// calls in one transaction.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Account is a signed-in account.
type Account struct {
	ID    int64
	Email string
	Role  string
}

// IsAdmin reports whether the account is the admin.
func (a Account) IsAdmin() bool {
	return a.Role == RoleAdmin
}

// ValidEmail reports whether s is a plain email address, e.g.
// name@example.org: no display name, no angle brackets, at most
// MaxEmailLength characters.
func ValidEmail(s string) bool {
	if len(s) > MaxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s
}

// AdminExists reports whether the admin account exists, which means setup
// is finished (D127).
func AdminExists(ctx context.Context, db DBTX) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM accounts WHERE role = 'admin')").Scan(&exists)
	return exists, err
}

// CreateAdmin creates the admin account, active and signed in at now, and
// returns its id (FR-ACC-17). If an admin exists already it creates nothing
// and returns ErrAdminExists: there is exactly one admin (FR-ACC-14). The
// check and the insert are one statement, so two requests at the same time
// can't both create one.
func CreateAdmin(ctx context.Context, db DBTX, email string, now time.Time) (int64, error) {
	res, err := db.ExecContext(ctx, `
		INSERT INTO accounts (email, role, status, created_at, last_sign_in_at)
		SELECT ?, 'admin', 'active', ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE role = 'admin')`,
		email, now.Unix(), now.Unix())
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, ErrAdminExists
	}
	return res.LastInsertId()
}

// NewSession signs an account in: it creates a session valid for lifetime
// (the appendix A parameter) and returns its token, for the session cookie.
// Only the token's hash is stored (FR-ACC-09, NFR-SEC-02).
func NewSession(ctx context.Context, db DBTX, accountID int64, now time.Time, lifetime time.Duration) (string, error) {
	token := rand.Text() // 130 random bits
	_, err := db.ExecContext(ctx, `
		INSERT INTO account_sessions (token_hash, account_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)`,
		hash(token), accountID, now.Unix(), now.Add(lifetime).Unix())
	if err != nil {
		return "", err
	}
	return token, nil
}

// SessionAccount returns the account signed in with a session token. It
// returns ErrNoSession if there is no such session, it has expired, or the
// account isn't active.
//
// A session is renewed on use (FR-ACC-09, D141), at most once every
// renewEvery: when renewed is true, the session lasts lifetime from now,
// and the cookie must be set again with that lifetime. A session that would
// last longer than lifetime, because the parameter was lowered, is
// shortened the same way. With renew false, nothing changes: for a
// response that must not set a cookie.
func SessionAccount(ctx context.Context, db DBTX, token string, now time.Time, lifetime time.Duration, renew bool) (acc Account, renewed bool, err error) {
	var expiresAt int64
	err = db.QueryRowContext(ctx, `
		SELECT a.id, a.email, a.role, s.expires_at
		FROM account_sessions s JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND a.status = 'active'`,
		hash(token), now.Unix()).Scan(&acc.ID, &acc.Email, &acc.Role, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, false, ErrNoSession
	}
	if err != nil {
		return Account{}, false, err
	}
	if !renew {
		return acc, false, nil
	}
	target := now.Add(lifetime)
	expires := time.Unix(expiresAt, 0)
	renewed = expires.Before(target.Add(-renewEvery)) || expires.After(target)
	if renewed {
		_, err = db.ExecContext(ctx,
			"UPDATE account_sessions SET expires_at = ? WHERE token_hash = ?",
			target.Unix(), hash(token))
		if err != nil {
			return Account{}, false, err
		}
	}
	return acc, renewed, nil
}

// EndSession signs out: it deletes the session of a token (FR-ACC-10).
func EndSession(ctx context.Context, db DBTX, token string) error {
	_, err := db.ExecContext(ctx, "DELETE FROM account_sessions WHERE token_hash = ?", hash(token))
	return err
}

// hash returns what is stored of a secret token: its SHA-256 hash (D78).
// Tokens are random and long, so a plain hash is enough: there is nothing
// to guess.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
