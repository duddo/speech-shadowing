package accounts

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The admin's management of author accounts (FR-ACC-11…14, D55, D122,
// D128, D200). Only authors are managed: the admin account can't be
// revoked or deleted, and the admin role can't be granted (FR-ACC-14).

// Statuses (FR-ACC-01).
const (
	StatusInvited = "invited"
	StatusActive  = "active"
	StatusRevoked = "revoked"
)

var (
	// ErrNotFound is returned for an account id that names no account.
	ErrNotFound = errors.New("no such account")
	// ErrNotAllowed is returned for an action the account's role or status
	// doesn't allow: the admin account, or e.g. resending the invitation of
	// an active author.
	ErrNotAllowed = errors.New("not allowed for this account")
	// ErrEmailTaken is returned by Invite when the email has an account
	// already, ignoring case (FR-ACC-01).
	ErrEmailTaken = errors.New("the email has an account already")
	// ErrHasExercises is returned by Delete for an author with exercises
	// (D128).
	ErrHasExercises = errors.New("the account has exercises")
)

// Listed is an account as the accounts page shows it (FR-ACC-12).
type Listed struct {
	ID         int64
	Email      string
	Role       string
	Status     string
	LastSignIn time.Time // zero if never signed in
	Exercises  int       // how many exercises it authored: Delete needs none
}

// List returns every account: the admin first, then the authors by email
// (FR-ACC-12).
func List(ctx context.Context, db *sql.DB) ([]Listed, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT a.id, a.email, a.role, a.status, a.last_sign_in_at,
		       (SELECT count(*) FROM exercises e WHERE e.author_id = a.id)
		FROM accounts a
		ORDER BY a.role = 'admin' DESC, a.email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Listed
	for rows.Next() {
		var l Listed
		var last sql.NullInt64
		if err := rows.Scan(&l.ID, &l.Email, &l.Role, &l.Status, &last, &l.Exercises); err != nil {
			return nil, err
		}
		if last.Valid {
			l.LastSignIn = time.Unix(last.Int64, 0)
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// Invite creates an invited author account for email, with an invitation
// link valid for validity, and returns the account's id and the link's
// token (FR-ACC-11). It returns ErrEmailTaken if the email has an account.
// The account stays if the email then can't be sent: the admin resends it
// (FR-ACC-21, D129).
func Invite(ctx context.Context, db *sql.DB, email string, now time.Time, validity time.Duration) (id int64, token string, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		// INSERT OR IGNORE skips the row if the email is taken: the UNIQUE
		// constraint, case ignored, decides, so two invitations at the same
		// time can't both create one.
		res, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO accounts (email, role, status, created_at)
			VALUES (?, 'author', 'invited', ?)`, email, now.Unix())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrEmailTaken
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		token, err = newLink(ctx, tx, id, PurposeInvitation, now, validity)
		return err
	})
	return id, token, err
}

// ResendInvitation creates a new invitation link, valid for validity, for
// an invited author, and returns its token and the email to send it to
// (FR-ACC-11). The older link stops working (D129).
func ResendInvitation(ctx context.Context, db *sql.DB, id int64, now time.Time, validity time.Duration) (token, to string, err error) {
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		acc, err := author(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Status != StatusInvited {
			return ErrNotAllowed
		}
		to = acc.Email
		token, err = newLink(ctx, tx, id, PurposeInvitation, now, validity)
		return err
	})
	return token, to, err
}

// Revoke revokes an invited or active author: its sessions end and its
// unused links are deleted. Its exercises stay; only the admin manages
// them from then on (FR-ACC-13, D55, D122). Revoking an invited author
// cancels the invitation (D200).
func Revoke(ctx context.Context, db *sql.DB, id int64) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		acc, err := author(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Status == StatusRevoked {
			return ErrNotAllowed
		}
		for _, q := range []string{
			"UPDATE accounts SET status = 'revoked' WHERE id = ?",
			"DELETE FROM account_sessions WHERE account_id = ?",
			"DELETE FROM sign_in_links WHERE account_id = ? AND used_at IS NULL",
		} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Reinstate makes a revoked author active again: it manages its exercises
// again, and signs in with a magic link as usual (FR-ACC-13, D122). An
// author revoked while invited becomes active too (D200).
func Reinstate(ctx context.Context, db *sql.DB, id int64) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		acc, err := author(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Status != StatusRevoked {
			return ErrNotAllowed
		}
		_, err = tx.ExecContext(ctx, "UPDATE accounts SET status = 'active' WHERE id = ?", id)
		return err
	})
}

// Delete deletes a revoked author with no exercises, with its sessions and
// links (FR-ACC-13, D128). It returns ErrHasExercises if the author has
// any.
func Delete(ctx context.Context, db *sql.DB, id int64) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		acc, err := author(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Status != StatusRevoked {
			return ErrNotAllowed
		}
		var has bool
		err = tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM exercises WHERE author_id = ?)", id).Scan(&has)
		if err != nil {
			return err
		}
		if has {
			return ErrHasExercises
		}
		// Sessions and links go with it: ON DELETE CASCADE (06.01).
		_, err = tx.ExecContext(ctx, "DELETE FROM accounts WHERE id = ?", id)
		return err
	})
}

// managed is what the actions need to know of an account.
type managed struct {
	Email, Status string
}

// author returns the author account id, or ErrNotFound if there is none,
// or ErrNotAllowed if it is the admin (FR-ACC-14).
func author(ctx context.Context, tx *sql.Tx, id int64) (managed, error) {
	var acc managed
	var role string
	err := tx.QueryRowContext(ctx, "SELECT email, role, status FROM accounts WHERE id = ?", id).
		Scan(&acc.Email, &role, &acc.Status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return managed{}, ErrNotFound
	case err != nil:
		return managed{}, err
	case role != RoleAuthor:
		return managed{}, ErrNotAllowed
	}
	return acc, nil
}
