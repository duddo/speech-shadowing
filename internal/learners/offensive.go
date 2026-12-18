package learners

import (
	_ "embed"
	"strings"

	"github.com/duddo/speech-shadowing/internal/fold"
)

// The offensive-word lists (FR-LRN-08, D29), English and Italian, as
// published by "List of Dirty, Naughty, Obscene, and Otherwise Bad Words"
// under CC-BY-4.0, credited in NOTICE (D105). One entry per line; an entry
// may be several words, e.g. "testa di cazzo".

//go:embed wordlists/en.txt
var listEN string

//go:embed wordlists/it.txt
var listIT string

// offensiveEntries holds every entry of the lists as its words, in
// skeleton form, filed under its first word.
var offensiveEntries = loadEntries(listEN, listIT)

// Offensive reports whether a nickname contains an entry of the lists, as
// whole words (D191). The nickname is split into words at spaces, "_",
// "-" and capitals, so "BlueOtter" is "blue" and "otter"; a word that
// only contains a listed one, e.g. "Butterfly", doesn't match. Case and
// the common letter swaps are ignored, e.g. "0" for "o" (FR-LRN-08).
//
// Digits are read in three ways, and any of them may match: as the
// letters they stand for ("4ss"), as a suffix to drop ("Shit42"), and as
// spaces ("Shit42Fuck" also splits at the capital).
func Offensive(nickname string) bool {
	tokens := splitWords(nickname)
	var swapped, trimmed, letters []string
	for _, t := range tokens {
		swapped = append(swapped, skeleton(t))
		if core := strings.Trim(t, "0123456789"); core != "" {
			trimmed = append(trimmed, skeleton(core))
		}
		for _, run := range strings.FieldsFunc(t, isDigit) {
			letters = append(letters, skeleton(run))
		}
	}
	return containsEntry(swapped) || containsEntry(trimmed) || containsEntry(letters)
}

// containsEntry reports whether an entry of the lists appears in words,
// its words in a row.
func containsEntry(words []string) bool {
	for i, w := range words {
		for _, entry := range offensiveEntries[w] {
			if len(entry) <= len(words)-i && equal(entry, words[i:i+len(entry)]) {
				return true
			}
		}
	}
	return false
}

func equal(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// splitWords splits a nickname into its words: at spaces, "_" and "-", and
// before a capital that starts a word: "BlueOtter" → "Blue", "Otter";
// "XXXFuck" → "XXX", "Fuck"; "BLUE" stays one word.
func splitWords(s string) []string {
	var words []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '_' || r == '-' }) {
		start := 0
		for i := 1; i < len(part); i++ {
			if !isUpper(part[i]) {
				continue
			}
			prev := part[i-1]
			if !isUpper(prev) || (i+1 < len(part) && isLower(part[i+1])) {
				words = append(words, part[start:i])
				start = i
			}
		}
		words = append(words, part[start:])
	}
	return words
}

// swaps undoes the common letter swaps: a digit written for the letter it
// looks like (FR-LRN-08). "1" stands for both "i" and "l", so every "l" is
// read as "i" too, in the nickname and in the lists alike.
var swaps = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "8", "b", "l", "i")

// skeleton is a word as it is compared: lower case, without accents, the
// letter swaps undone.
func skeleton(w string) string {
	return swaps.Replace(fold.String(w))
}

// loadEntries reads the lists. An entry's words are its runs of letters and
// digits, so "g-spot" is "g", "spot"; an entry with none, e.g. an emoji,
// can't be in a nickname and is left out.
func loadEntries(lists ...string) map[string][][]string {
	entries := map[string][][]string{}
	for _, list := range lists {
		for line := range strings.Lines(list) {
			words := strings.FieldsFunc(fold.String(line), func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
			})
			if len(words) == 0 {
				continue
			}
			for i, w := range words {
				words[i] = skeleton(w)
			}
			entries[words[0]] = append(entries[words[0]], words)
		}
	}
	return entries
}

func isUpper(b byte) bool { return b >= 'A' && b <= 'Z' }
func isLower(b byte) bool { return b >= 'a' && b <= 'z' }
func isDigit(r rune) bool { return r >= '0' && r <= '9' }
