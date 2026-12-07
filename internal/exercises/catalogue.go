package exercises

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
)

// Entry is one exercise in the catalogue (FR-CAT-03), with the learner's
// progress on it.
type Entry struct {
	ID          int64
	Title       string
	Description string
	Segments    int
	// Attempted is how many of the segments the learner has attempted; 0
	// if none, or no learner.
	Attempted int
	// Score is the exercise score: the mean of the learner's best score on
	// each segment, unattempted segments counting 0 (FR-CAT-04, D40).
	Score float64
}

// Catalogue returns the published exercises, the last published first
// (FR-CAT-01, D142), with the progress of learner learnerID; 0 is no
// learner.
func Catalogue(ctx context.Context, db *sql.DB, learnerID int64) ([]Entry, error) {
	// best: the learner's best score on each segment they attempted.
	rows, err := db.QueryContext(ctx, `WITH best AS (
			SELECT s.exercise_id, max(a.score) AS score
			FROM attempts a JOIN segments s ON s.id = a.segment_id
			WHERE a.learner_id = ?
			GROUP BY a.segment_id)
		SELECT e.id, e.title, e.description,
			(SELECT count(*) FROM segments s WHERE s.exercise_id = e.id),
			(SELECT count(*) FROM best b WHERE b.exercise_id = e.id),
			(SELECT coalesce(sum(b.score), 0) FROM best b WHERE b.exercise_id = e.id)
		FROM exercises e
		WHERE e.status = ?
		ORDER BY e.published_at DESC, e.id DESC`, learnerID, Published)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Entry
	for rows.Next() {
		var e Entry
		var sum float64
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.Segments, &e.Attempted, &sum); err != nil {
			return nil, err
		}
		if e.Segments > 0 { // always, once published (FR-AUT-15)
			e.Score = sum / float64(e.Segments)
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// Search returns the entries whose title or description contains query,
// ignoring case and accents (FR-CAT-05). An empty query keeps every entry.
func Search(list []Entry, query string) []Entry {
	q := fold(strings.TrimSpace(query))
	if q == "" {
		return list
	}
	var found []Entry
	for _, e := range list {
		if strings.Contains(fold(e.Title), q) || strings.Contains(fold(e.Description), q) {
			found = append(found, e)
		}
	}
	return found
}

// fold returns s in lower case, without the accents of Latin letters, e.g.
// "Perché" → "perche".
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if plain, ok := unaccented[r]; ok {
			return plain
		}
		return r
	}, s)
}

// unaccented maps the lower-case accented Latin letters of Western European
// languages, Italian's included, to their plain letter. The standard library
// has no Unicode decomposition, and these are the letters titles use.
var unaccented = func() map[rune]rune {
	m := map[rune]rune{}
	for plain, accented := range map[rune]string{
		'a': "àáâãäåāăą",
		'c': "çćĉċč",
		'e': "èéêëēĕėęě",
		'i': "ìíîïĩīĭįı",
		'n': "ñńņňŉ",
		'o': "òóôõöøōŏő",
		'u': "ùúûüũūŭůűų",
		'y': "ýÿŷ",
		's': "śŝşš",
		'z': "źżž",
	} {
		for _, r := range accented {
			m[r] = plain
		}
	}
	return m
}()
