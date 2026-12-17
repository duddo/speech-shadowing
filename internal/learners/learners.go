// Package learners holds the learners: a nickname and a secret token kept in
// a cookie, created when a visitor first presses "Start exercise" (04.05 LRN,
// ADR 008).
package learners

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"strconv"
	"time"
)

// ErrNotFound is returned by ByToken when no learner has the token
// (FR-LRN-05).
var ErrNotFound = errors.New("no learner with this token")

// renewEvery is how often a learner's activity is recorded, and the cookie
// renewed, while they use the app. Every request would write to the
// database on every request; once an hour is precise enough for an
// inactivity of months (FR-LRN-11).
const renewEvery = time.Hour

// suffixTries is how many numeric suffixes are tried when a nickname is
// taken (D44). With thousands of word pairs and up to 9999 suffixes, a
// second try is already rare.
const suffixTries = 10

// Learner is a learner, as the pages show them.
type Learner struct {
	ID       int64
	Nickname string
}

// Create creates a learner with a random nickname (FR-LRN-02, 06) and
// returns it with its token, for the cookie. Only the token's hash is
// stored (FR-LRN-03).
func Create(ctx context.Context, db *sql.DB, now time.Time) (Learner, string, error) {
	token := rand.Text() // 130 random bits
	base := newName()
	for i := range suffixTries + 1 {
		nickname := base
		if i > 0 { // taken: add a suffix of up to 4 digits (D44, D146)
			nickname += strconv.Itoa(1 + mrand.IntN(9999))
		}
		// DO NOTHING on a taken nickname, compared ignoring case.
		res, err := db.ExecContext(ctx, `INSERT INTO learners (nickname, token_hash, created_at, last_active_at)
			VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, nickname, hash(token), now.Unix(), now.Unix())
		if err != nil {
			return Learner{}, "", err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			id, err := res.LastInsertId()
			return Learner{ID: id, Nickname: nickname}, token, err
		}
	}
	return Learner{}, "", fmt.Errorf("no free nickname for %s after %d suffixes", base, suffixTries)
}

// ByToken returns the learner with a token, or ErrNotFound. It records the
// learner's activity (FR-LRN-11), at most once every renewEvery: when
// renewed is true, the cookie must be set again, to last its full lifetime
// from now (FR-LRN-04). With renew false, nothing is recorded: for a
// response that must not set a cookie.
func ByToken(ctx context.Context, db *sql.DB, token string, now time.Time, renew bool) (l Learner, renewed bool, err error) {
	var lastActive int64
	err = db.QueryRowContext(ctx, `SELECT id, nickname, last_active_at FROM learners WHERE token_hash = ?`,
		hash(token)).Scan(&l.ID, &l.Nickname, &lastActive)
	if errors.Is(err, sql.ErrNoRows) {
		return Learner{}, false, ErrNotFound
	}
	if err != nil {
		return Learner{}, false, err
	}
	if !renew || now.Sub(time.Unix(lastActive, 0)) < renewEvery {
		return l, false, nil
	}
	_, err = db.ExecContext(ctx, `UPDATE learners SET last_active_at = ? WHERE id = ?`, now.Unix(), l.ID)
	return l, err == nil, err
}

// newName is randomName, replaced in tests.
var newName = randomName

// randomName returns an adjective and an animal, e.g. "BlueOtter" (FR-LRN-06).
func randomName() string {
	return adjectives[mrand.IntN(len(adjectives))] + animals[mrand.IntN(len(animals))]
}

// hash returns what is stored of a token: its SHA-256 hash (D43). Tokens
// are random and long, so a plain hash is enough.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
