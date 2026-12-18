package learners

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Why a new nickname is refused (FR-LRN-07…09, S6).
var (
	ErrNicknameCharacters = errors.New("nickname has characters that aren't allowed")
	ErrNicknameLength     = errors.New("nickname too short or too long")
	ErrNicknameOffensive  = errors.New("nickname contains an offensive word")
	ErrNicknameTaken      = errors.New("nickname already in use")
)

// CleanNickname returns a nickname as typed without its leading and
// trailing spaces, and with each inner run of spaces made one (FR-LRN-07).
// Only spaces: a tab is an invalid character.
func CleanNickname(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' }), " ")
}

// CheckNickname checks a cleaned nickname: its characters, its length
// from minLen to maxLen characters (FR-LRN-07, D135), and the
// offensive-word lists (FR-LRN-08). Whether it is taken is up to
// SetNickname.
func CheckNickname(nickname string, minLen, maxLen int) error {
	for _, r := range nickname {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ' ' || r == '_' || r == '-') {
			return ErrNicknameCharacters
		}
	}
	// ASCII only, so a byte is a character.
	if len(nickname) < minLen || len(nickname) > maxLen {
		return ErrNicknameLength
	}
	if Offensive(nickname) {
		return ErrNicknameOffensive
	}
	return nil
}

// SetNickname gives learner id a new nickname, as typed: cleaned, then
// checked (CheckNickname). It returns the nickname saved, or why it was
// refused: ErrNicknameTaken if another learner has it, ignoring case
// (FR-LRN-09). The learner's own nickname in another case is not taken.
func SetNickname(ctx context.Context, db *sql.DB, id int64, typed string, minLen, maxLen int) (string, error) {
	nickname := CleanNickname(typed)
	if err := CheckNickname(nickname, minLen, maxLen); err != nil {
		return nickname, err
	}
	// The unique index compares ignoring case (06.01); OR IGNORE skips the
	// row instead of failing when another learner has the nickname.
	res, err := db.ExecContext(ctx, `UPDATE OR IGNORE learners SET nickname = ? WHERE id = ?`, nickname, id)
	if err != nil {
		return nickname, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return nickname, err
	}
	// Nothing changed: taken, or the learner is gone, e.g. forgotten in
	// another tab.
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM learners WHERE id = ?)`, id).Scan(&exists); err != nil {
		return nickname, err
	}
	if !exists {
		return nickname, ErrNotFound
	}
	return nickname, ErrNicknameTaken
}

// Forget deletes learner id and, by the foreign key, all their attempts
// (FR-LRN-10, D22). Nothing of the learner is left.
func Forget(ctx context.Context, db *sql.DB, id int64) error {
	_, err := db.ExecContext(ctx, `DELETE FROM learners WHERE id = ?`, id)
	return err
}
