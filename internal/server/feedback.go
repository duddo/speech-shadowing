package server

import (
	"slices"
	"strings"
	"unicode"

	"github.com/duddo/speech-shadowing/internal/scoring"
)

// The feedback on a take (06.03 S3, D204): the words of the diff, each
// mistake numbered, and a card per mistake that says what to fix.

// wordView is a word of the diff as the result shows it.
type wordView struct {
	scoring.Word
	Number int // the mistake it belongs to; 0 if it is matched
}

// The kinds of fix card.
const (
	fixWrong  = "wrong"  // Say "Word". You said "Heard".
	fixMissed = "missed" // Don't skip "Word". It goes before "Next".
	fixExtra  = "extra"  // No "Word" before "Next".
	fixTwice  = "twice"  // Say "Word" only once.
)

// fixCard says how to fix one mistake. Its words are quoted without the
// punctuation around them.
type fixCard struct {
	Number int
	Kind   string
	Word   string // the word to say, or not to say
	Heard  string // for fixWrong; "" when it isn't to be shown
	// Next is the reference word after the mistake, or, with After, the one
	// before it, at the end of the text. "" when there is no need to name it.
	Next  string
	After bool
}

// feedback numbers the mistakes of a diff, in the order of the text, and
// makes their cards.
func feedback(words []scoring.Word) ([]wordView, []fixCard) {
	views := make([]wordView, len(words))
	var cards []fixCard
	var first, last []int // for each card: its first and last word
	wrong := -1           // the latest card of a wrong word
	for i, w := range words {
		views[i] = wordView{Word: w}
		if w.Mark == scoring.Matched {
			continue
		}
		c := fixCard{Number: len(cards) + 1, Word: quoted(w.Text)}
		switch w.Mark {
		case scoring.Wrong:
			// Heard is empty when it is shown with an earlier word: the two
			// are one mistake.
			if w.Heard == "" && wrong >= 0 {
				cards[wrong].Word += " " + c.Word
				last[wrong] = i
				views[i].Number = cards[wrong].Number
				continue
			}
			c.Kind, c.Heard = fixWrong, quoted(w.Heard)
			wrong = len(cards)
		case scoring.Missed:
			// Missed words in a row are one mistake.
			if n := len(cards); n > 0 && cards[n-1].Kind == fixMissed && !spoken(words[last[n-1]+1:i]) {
				cards[n-1].Word = quoted(cards[n-1].Word + " " + w.Text)
				last[n-1] = i
				views[i].Number = cards[n-1].Number
				continue
			}
			c.Kind = fixMissed
		case scoring.Extra:
			c.Kind = fixExtra
			if repeats(words, i) {
				c.Kind = fixTwice
			}
		}
		views[i].Number = c.Number
		cards = append(cards, c)
		first, last = append(first, i), append(last, i)
	}

	for n := range cards {
		c := &cards[n]
		if hasDigit(c.Heard) && !hasDigit(c.Word) {
			c.Heard = ""
		}
		if c.Kind != fixMissed && c.Kind != fixExtra {
			continue
		}
		c.Next = neighbour(words, last[n], 1)
		if c.Next == "" {
			c.Next, c.After = neighbour(words, first[n], -1), true
		}
		// "It goes before very" doesn't help with a missed "very".
		if c.Kind == fixMissed && strings.EqualFold(c.Next, c.Word) {
			c.Next = ""
		}
	}
	return views, cards
}

// quoted is a word, or words, without the punctuation around them.
func quoted(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("$£€%", r)
	})
}

// spoken reports whether any of the words is one to say: not, e.g., a dash.
func spoken(words []scoring.Word) bool {
	return slices.ContainsFunc(words, func(w scoring.Word) bool { return quoted(w.Text) != "" })
}

// neighbour returns the closest word of the reference text from words[i],
// going forwards (step 1) or backwards (-1), or "" if there is none.
func neighbour(words []scoring.Word, i, step int) string {
	for i += step; i >= 0 && i < len(words); i += step {
		if w := words[i]; w.Mark != scoring.Extra && quoted(w.Text) != "" {
			return quoted(w.Text)
		}
	}
	return ""
}

// repeats reports whether the extra word words[i] is the same as a matched
// word next to it: it was said twice.
func repeats(words []scoring.Word, i int) bool {
	for _, step := range []int{-1, 1} {
		for j := i + step; j >= 0 && j < len(words); j += step {
			w := words[j]
			if w.Mark == scoring.Extra || quoted(w.Text) == "" {
				continue
			}
			if w.Mark == scoring.Matched && strings.EqualFold(quoted(w.Text), quoted(words[i].Text)) {
				return true
			}
			break
		}
	}
	return false
}

func hasDigit(s string) bool {
	return strings.ContainsFunc(s, unicode.IsDigit)
}
