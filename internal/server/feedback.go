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
	fixOnce   = "once"   // Say "Word" only once. You said it multiple times.
	fixRepeat = "repeat" // Say "Word", where the text itself repeats it. You said it multiple times.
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
	var first, last []int     // for each card: its first and last word
	wrong := -1               // the latest card of a wrong word
	repeated := map[int]int{} // the card of a word said too often, by where it starts in the reference
	var early []int           // extra words to show with the wrong word after them
	for i, w := range words {
		views[i] = wordView{Word: w}
		if w.Mark == scoring.Matched {
			continue
		}
		if w.Mark == scoring.Extra {
			// The word was said along with something else heard in its place,
			// e.g. "can can't" for "can": the two are one mistake.
			if n := next(words, i, 1); len(early) > 0 || n >= 0 && words[n].Mark == scoring.Wrong && sameWord(words[n], w) {
				early = append(early, i)
				continue
			}
			if p := next(words, i, -1); p >= 0 && wrong >= 0 && words[p].Mark == scoring.Wrong && sameWord(words[p], w) {
				cards[wrong].Heard = quoted(cards[wrong].Heard + " " + w.Text)
				views[i].Number = cards[wrong].Number
				continue
			}
		}
		c := fixCard{Number: len(cards) + 1, Word: quoted(w.Text)}
		switch w.Mark {
		case scoring.Wrong:
			// Heard is empty when it is shown with an earlier word: the two
			// are one mistake.
			if w.Heard == "" && wrong >= 0 && len(early) == 0 {
				// With the words in between, even if they are right: "one
				// hundred five" for "206".
				cards[wrong].Word = phrase(words[first[wrong] : i+1])
				last[wrong] = i
				views[i].Number = cards[wrong].Number
				continue
			}
			var heard []string
			for _, j := range early {
				heard = append(heard, words[j].Text)
				views[j].Number = c.Number
			}
			early = nil
			c.Kind, c.Heard = fixWrong, quoted(strings.Join(append(heard, w.Heard), " "))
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
			if start, end, ok := repeats(words, i); ok {
				// However many times it was said, it is one mistake.
				if n, ok := repeated[start]; ok {
					views[i].Number = cards[n].Number
					continue
				}
				repeated[start] = len(cards)
				c.Kind, c.Word = fixOnce, quoted(words[start].Text)
				if start != end {
					c.Kind, c.Word = fixRepeat, phrase(words[start:end+1])
				}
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
		if c.Kind == fixMissed && scoring.SameWord(c.Next, c.Word) {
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

// phrase is the reference text of the words, each without the punctuation
// around it.
func phrase(words []scoring.Word) string {
	var parts []string
	for _, w := range words {
		if q := quoted(w.Text); w.Mark != scoring.Extra && q != "" {
			parts = append(parts, q)
		}
	}
	return strings.Join(parts, " ")
}

// next returns the index of the closest word of the reference text from
// words[i], going forwards (step 1) or backwards (-1), or -1 if there is
// none.
func next(words []scoring.Word, i, step int) int {
	for i += step; i >= 0 && i < len(words); i += step {
		if w := words[i]; w.Mark != scoring.Extra && quoted(w.Text) != "" {
			return i
		}
	}
	return -1
}

// neighbour returns the word that next finds, or "" if there is none.
func neighbour(words []scoring.Word, i, step int) string {
	if n := next(words, i, step); n >= 0 {
		return quoted(words[n].Text)
	}
	return ""
}

// repeats reports whether the extra word words[i] is the same as a matched
// word next to it: it was said too many times. The reference text has that
// word from words[start] to words[end], more than once if they differ, e.g.
// "very, very".
func repeats(words []scoring.Word, i int) (start, end int, ok bool) {
	for _, step := range []int{-1, 1} {
		n := next(words, i, step)
		if n < 0 || words[n].Mark != scoring.Matched || !sameWord(words[n], words[i]) {
			continue
		}
		start, end = n, n
		for p := next(words, start, -1); p >= 0 && sameWord(words[p], words[i]); p = next(words, p, -1) {
			start = p
		}
		for p := next(words, end, 1); p >= 0 && sameWord(words[p], words[i]); p = next(words, p, 1) {
			end = p
		}
		return start, end, true
	}
	return 0, 0, false
}

// sameWord ignores the punctuation around the words.
func sameWord(a, b scoring.Word) bool {
	return scoring.SameWord(quoted(a.Text), quoted(b.Text))
}

func hasDigit(s string) bool {
	return strings.ContainsFunc(s, unicode.IsDigit)
}
