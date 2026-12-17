package accounts

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

// Sign-in links: magic links, invitations and recovery links (FR-ACC-04,
// 06, 07, 08, 11, 20). A link carries a random token; only its hash is
// stored. It works once, before it expires, for an account that isn't
// revoked.

// Purposes of a link (06.01).
const (
	PurposeSignIn     = "sign_in"
	PurposeInvitation = "invitation"
	PurposeRecovery   = "recovery"
)

var (
	// ErrNoAccount is returned by SignInLink when the email belongs to no
	// account that may sign in, and by RecoveryLink when there is no admin
	// yet.
	ErrNoAccount = errors.New("no such account")
	// ErrInvalidLink is returned for a link that is unknown, expired, used,
	// or of a revoked account (FR-ACC-08, D122). The cases aren't told
	// apart: they show the same error.
	ErrInvalidLink = errors.New("the link is unknown, expired or used")
)

// SignInLink creates a magic link, valid for validity, for the account with
// this email, if it is invited or active (FR-ACC-04). It returns the link's
// token and the account's email as stored, to send the link to.
func SignInLink(ctx context.Context, db *sql.DB, email string, now time.Time, validity time.Duration) (token, to string, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `
			SELECT id, email FROM accounts
			WHERE email = ? AND status IN ('invited', 'active')`, email).Scan(&id, &to)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoAccount
		}
		if err != nil {
			return err
		}
		token, err = newLink(ctx, tx, id, PurposeSignIn, now, validity)
		return err
	})
	return token, to, err
}

// RecoveryLink creates a recovery link for the admin, valid for validity,
// and returns its token (FR-ACC-20). It returns ErrNoAccount if setup isn't
// finished.
func RecoveryLink(ctx context.Context, db *sql.DB, now time.Time, validity time.Duration) (token string, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE role = 'admin'").Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoAccount
		}
		if err != nil {
			return err
		}
		token, err = newLink(ctx, tx, id, PurposeRecovery, now, validity)
		return err
	})
	return token, err
}

// newLink stores a new link for an account and returns its token. It
// deletes the account's older unused links first: an account has one live
// link at most (FR-ACC-04, D129).
func newLink(ctx context.Context, tx *sql.Tx, accountID int64, purpose string, now time.Time, validity time.Duration) (string, error) {
	_, err := tx.ExecContext(ctx,
		"DELETE FROM sign_in_links WHERE account_id = ? AND used_at IS NULL", accountID)
	if err != nil {
		return "", err
	}
	token := rand.Text() // 130 random bits
	_, err = tx.ExecContext(ctx, `
		INSERT INTO sign_in_links (token_hash, account_id, purpose, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`,
		hash(token), accountID, purpose, now.Unix(), now.Add(validity).Unix())
	if err != nil {
		return "", err
	}
	return token, nil
}

// Link is a link that works: what its page needs to know.
type Link struct {
	Purpose string
	// Status is the account's status: invited or active. T20 uses it for
	// the author terms on an invitation's page (FR-ACC-07).
	Status string
}

// CheckLink returns the link of a token if it works now, without using it:
// loading the link's page must not use it up (FR-ACC-07, D54). Otherwise it
// returns ErrInvalidLink.
func CheckLink(ctx context.Context, db DBTX, token string, now time.Time) (Link, error) {
	var l Link
	err := db.QueryRowContext(ctx, `
		SELECT l.purpose, a.status
		FROM sign_in_links l JOIN accounts a ON a.id = l.account_id
		WHERE l.token_hash = ? AND l.used_at IS NULL AND l.expires_at > ?
		  AND a.status IN ('invited', 'active')`,
		hash(token), now.Unix()).Scan(&l.Purpose, &l.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrInvalidLink
	}
	return l, err
}

// UseLink signs in with a link (FR-ACC-08): it marks the link used, makes
// an invited account active, records the sign-in, and creates a session
// valid for lifetime. It returns the session's token, the account and the
// link's purpose, or ErrInvalidLink. Marking the link used is one
// statement, so two requests with the same link can't both sign in. A
// recovery link first ends every session of the admin (D190): it is the
// way back in when the admin's access may be in someone else's hands.
func UseLink(ctx context.Context, db *sql.DB, token string, now time.Time, lifetime time.Duration) (session string, acc Account, purpose string, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			UPDATE sign_in_links SET used_at = ?
			WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?
			  AND account_id IN (SELECT id FROM accounts WHERE status IN ('invited', 'active'))
			RETURNING account_id, purpose`,
			now.Unix(), hash(token), now.Unix()).Scan(&acc.ID, &purpose)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidLink
		}
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `
			UPDATE accounts SET status = 'active', last_sign_in_at = ?
			WHERE id = ?
			RETURNING email, role`,
			now.Unix(), acc.ID).Scan(&acc.Email, &acc.Role)
		if err != nil {
			return err
		}
		if purpose == PurposeRecovery {
			if _, err := tx.ExecContext(ctx, "DELETE FROM account_sessions WHERE account_id = ?", acc.ID); err != nil {
				return err
			}
		}
		session, err = NewSession(ctx, tx, acc.ID, now, lifetime)
		return err
	})
	if err != nil {
		return "", Account{}, "", err
	}
	return session, acc, purpose, nil
}

// inTx runs f in a transaction, and commits if f returns no error.
func inTx(ctx context.Context, db *sql.DB, f func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
