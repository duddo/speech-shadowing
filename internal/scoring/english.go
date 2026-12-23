package scoring

import (
	"strings"
	"unicode"

	"github.com/duddo/speech-shadowing/internal/fold"
)

// English normalisation (FR-SCO-05, 06; D35): lower case without accents,
// no punctuation, hyphenated words split, and the equivalent forms of
// numbers, contractions and British and US spelling made the same.

// maxReadings caps the readings of one written word. A word has more than
// one only for an ambiguous contraction or number, and rarely two of them,
// e.g. "1990s-he'd".
const maxReadings = 16

// apostrophes are written the typewriter way: ’ (typographic) → '.
var apostrophes = strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'")

// SameWord reports whether two written words differ only in case, accents
// or the kind of apostrophe.
func SameWord(a, b string) bool {
	return apostrophes.Replace(fold.String(a)) == apostrophes.Replace(fold.String(b))
}

// englishReadings returns the ways of reading one written word, each a list
// of normalised words, the usual reading first. A word with no letters or
// digits, e.g. "–", has none.
func englishReadings(word string) [][]string {
	word = apostrophes.Replace(fold.String(word))
	readings := [][]string{nil}
	// Hyphens and slashes join words: "well-known" is "well known".
	for _, part := range strings.FieldsFunc(word, func(r rune) bool { return strings.ContainsRune("-‐–—/", r) }) {
		parts := partReadings(part)
		if len(parts) == 0 {
			continue
		}
		var joined [][]string
		for _, r := range readings {
			for _, p := range parts {
				if len(joined) < maxReadings {
					joined = append(joined, append(append([]string{}, r...), p...))
				}
			}
		}
		readings = joined
	}
	if len(readings[0]) == 0 {
		return nil
	}
	return readings
}

// partReadings reads a part of a word, without hyphens.
func partReadings(part string) [][]string {
	// Punctuation around it goes, quotes included; the signs of a number
	// stay.
	part = strings.TrimFunc(part, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("$£€%", r)
	})
	if readings, ok := numberReadings(part); ok {
		return readings
	}
	// Inside a word only letters, digits and apostrophes count, e.g.
	// "e.g" → "eg".
	part = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' {
			return r
		}
		return -1
	}, part)
	if part == "" {
		return nil
	}
	readings, ok := shortForms[part]
	if ok {
		return clone(readings)
	}
	readings = contractionReadings(part)
	for _, r := range readings {
		for i, w := range r {
			r[i] = usSpelling(strings.ReplaceAll(w, "'", ""))
		}
	}
	return readings
}

// irregular are the contractions the suffix rules don't cover.
var irregular = map[string][][]string{
	"won't":  {{"will", "not"}},
	"can't":  {{"can", "not"}},
	"cannot": {{"can", "not"}},
	"shan't": {{"shall", "not"}},
	"ain't":  {{"am", "not"}, {"is", "not"}, {"are", "not"}, {"has", "not"}, {"have", "not"}},
	"let's":  {{"let", "us"}},
	"y'all":  {{"you", "all"}},
}

// suffixes are the contractions by their ending, and what each ending may
// stand for (D108). "" is the word itself, without the apostrophe: "'s" is
// also a possessive, as in "Tom's".
var suffixes = []struct {
	suffix string
	words  []string
}{
	{"n't", []string{"not"}},
	{"'m", []string{"am"}},
	{"'re", []string{"are"}},
	{"'ve", []string{"have"}},
	{"'ll", []string{"will", "shall"}},
	{"'d", []string{"would", "had"}},
	{"'s", []string{"is", "has", ""}},
}

// shortForms are the other ways of writing a word that speech-to-text may
// use (D205). "St" is a saint or a street.
var shortForms = map[string][][]string{
	"ok":  {{"okay"}},
	"mr":  {{"mister"}},
	"mrs": {{"missus"}},
	"dr":  {{"doctor"}},
	"st":  {{"saint"}, {"street"}},
}

// contractionReadings expands a contraction, e.g. "don't" → "do not", into
// each of its readings (D108), and a short form before it into its long
// ones, e.g. "Dr's" → "doctor's" (D205). Any other word is read as it is.
func contractionReadings(w string) [][]string {
	if r, ok := irregular[w]; ok {
		return clone(r)
	}
	for _, s := range suffixes {
		base, ok := strings.CutSuffix(w, s.suffix)
		if !ok || base == "" {
			continue
		}
		bases, ok := shortForms[base]
		if !ok {
			bases = [][]string{{base}}
		}
		var readings [][]string
		for _, x := range s.words {
			for _, b := range bases {
				if x == "" {
					readings = append(readings, []string{b[0] + s.suffix})
				} else {
					readings = append(readings, []string{b[0], x})
				}
			}
		}
		return readings
	}
	return [][]string{{w}}
}

// clone copies readings, so that callers may change them.
func clone(readings [][]string) [][]string {
	c := make([][]string, len(readings))
	for i, r := range readings {
		c[i] = append([]string{}, r...)
	}
	return c
}
