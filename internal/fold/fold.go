// Package fold makes texts comparable regardless of case and accents: for
// the catalogue search (FR-CAT-05) and for scoring.
package fold

import (
	"strings"
	"unicode"
)

// String returns s in lower case, without the accents of Latin letters,
// e.g. "Perché" → "perche".
func String(s string) string {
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
// has no Unicode decomposition, and these are the letters of the texts here:
// exercise titles, and English with a few loanwords, e.g. "café".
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
