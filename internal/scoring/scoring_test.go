package scoring

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

// show writes a diff compactly: a matched word as it is, "word[heard]"
// for a wrong one, "-word" for a missed one, "+word" for an extra one.
func show(words []Word) string {
	var parts []string
	for _, w := range words {
		switch w.Mark {
		case Matched:
			parts = append(parts, w.Text)
		case Wrong:
			parts = append(parts, w.Text+"["+w.Heard+"]")
		case Missed:
			parts = append(parts, "-"+w.Text)
		case Extra:
			parts = append(parts, "+"+w.Text)
		}
	}
	return strings.Join(parts, " ")
}

// TestScore follows T16's acceptance criteria: reference and transcript
// pairs, with their expected scores and diffs.
func TestScore(t *testing.T) {
	for _, tt := range []struct {
		name, reference, transcript string
		score                       float64
		diff                        string
	}{
		// Short forms (D205).
		{"ok and titles", "OK, Mr. and Mrs. Hill saw Dr. Fox.", "okay mister and missus hill saw doctor fox", 1,
			"OK, Mr. and Mrs. Hill saw Dr. Fox."},
		{"saint and street", "St. Paul is in Baker St.", "Saint Paul is in Baker Street", 1,
			"St. Paul is in Baker St."},
		{"short form with a suffix", "The Dr's car is red.", "the doctor's car is red", 1, "The Dr's car is red."},
		{"short form with is", "Mr. Hill said the Dr's here.", "mister hill said the doctor is here", 1, "Mr. Hill said the Dr's here."},
		{"saint's", "St.'s day", "saint's day", 1, "St.'s day"},
		// Normalisation (FR-SCO-05): case, punctuation, spaces.
		{"same words", "Hello, how are you?", "hello   how are you", 1, "Hello, how are you?"},
		{"quotes and dashes", `She said "wait" – then left.`, "she said wait then left", 1, `She said "wait" – then left.`},

		// Errors (FR-SCO-08): 1 − errors / reference words.
		{"substitution", "I like green apples.", "I like grey apples", 0.75, "I like green[grey] apples."},
		{"deletion", "The cat sat on the mat.", "the cat sat on mat", 1 - 1.0/6, "The cat sat on -the mat."},
		{"insertion", "I am happy.", "I am very happy", 1 - 1.0/3, "I am +very happy."},
		{"missed first word", "Good morning!", "morning", 0.5, "-Good morning!"},
		{"floored at 0", "Yes.", "no no no no", 0, "Yes.[no] +no +no +no"},
		{"all different", "Thank you", "bank shoe", 0, "Thank[bank] you[shoe]"},

		// Contractions (FR-SCO-06, D107, D108): counted as their words.
		{"contraction said in full", "I don't know.", "I do not know", 1, "I don't know."},
		{"contraction written by STT", "I would go.", "I'd go", 1, "I would go."},
		{"contraction half said", "I don't know.", "I do know", 0.75, "I don't[do] know."},
		{"contraction missed", "Don't stop", "stop", 1.0 / 3, "-Don't stop"},
		{"he's: he has", "He's gone home.", "he has gone home", 1, "He's gone home."},
		{"he's: he is", "He's at home.", "he is at home", 1, "He's at home."},
		{"I'd: I had", "I'd seen it.", "I had seen it", 1, "I'd seen it."},
		{"I'll: I shall", "I'll be there.", "I shall be there", 1, "I'll be there."},
		{"can't, cannot", "You cannot park here.", "you can't park here", 1, "You cannot park here."},
		{"won't", "It won't rain.", "it will not rain", 1, "It won't rain."},
		{"typographic apostrophe", "We’re late.", "we are late", 1, "We’re late."},
		{"possessive", "Tom's bike is red.", "toms bike is red", 1, "Tom's bike is red."},

		// Numbers (FR-SCO-06).
		{"digit and word", "I have 5 cats.", "I have five cats", 1, "I have 5 cats."},
		{"year", "It was 1990.", "it was nineteen ninety", 1, "It was 1990."},
		{"year written by STT", "Born in nineteen ninety.", "born in 1990", 1, "Born in nineteen ninety."},
		{"wrong year", "It was nineteen eighty.", "it was 1990", 0.75, "It was nineteen eighty.[1990]"},
		{"cardinal with and", "There were 105 people.", "there were one hundred and five people", 1, "There were 105 people."},
		{"a hundred", "About 100 metres.", "about a hundred meters", 1, "About 100 metres."},
		{"thousands comma", "It costs 2,500 euros.", "it costs two thousand five hundred euros", 1, "It costs 2,500 euros."},
		{"ordinal", "On the 21st floor.", "on the twenty first floor", 1, "On the 21st floor."},
		{"decade", "Music from the 1980s.", "music from the nineteen eighties", 1, "Music from the 1980s."},
		{"percent", "50% of us agree.", "fifty per cent of us agree", 1, "50% of us agree."},
		{"decimal", "Pi is 3.14.", "pi is three point one four", 1, "Pi is 3.14."},
		{"dollars", "It costs $5.", "it costs five dollars", 1, "It costs $5."},
		{"pounds and pence", "Only £2.50!", "only two pounds fifty", 1, "Only £2.50!"},
		{"time", "See you at 7:30.", "see you at seven thirty", 1, "See you at 7:30."},
		{"o'clock", "It's 5:00.", "it's five o'clock", 1, "It's 5:00."},

		// British and US spelling (FR-SCO-06).
		{"spelling", "My favourite colour is grey.", "my favorite color is gray", 1, "My favourite colour is grey."},
		{"spelling forms", "We travelled to the centre.", "we traveled to the center", 1, "We travelled to the centre."},
		{"spelling -ise", "They organised a party.", "they organized a party", 1, "They organised a party."},

		// Hyphens (FR-SCO-06) and accents.
		{"hyphen in reference", "A well-known song.", "a well known song", 1, "A well-known song."},
		{"hyphen in transcript", "A brand new car.", "a brand-new car", 1, "A brand new car."},
		{"hyphen, extra part", "Let's go.", "let's go-kart", 2.0 / 3, "Let's go.[go-kart]"},
		{"accents", "Meet me at the café.", "meet me at the cafe", 1, "Meet me at the café."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Words{}.Score(tt.reference, tt.transcript, "en")
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(res.Score-tt.score) > 1e-9 {
				t.Errorf("score %.4f, want %.4f", res.Score, tt.score)
			}
			if got := show(res.Words); got != tt.diff {
				t.Errorf("diff %q, want %q", got, tt.diff)
			}
		})
	}
}

func TestScoreErrors(t *testing.T) {
	for _, transcript := range []string{"", "  ", "...", "– !"} {
		if _, err := (Words{}).Score("Hello.", transcript, "en"); !errors.Is(err, ErrNothingRecognised) {
			t.Errorf("transcript %q: %v, want ErrNothingRecognised", transcript, err)
		}
	}
	if _, err := (Words{}).Score("Bonjour.", "bonjour", "fr"); !errors.Is(err, ErrLanguage) {
		t.Errorf("French: %v, want ErrLanguage", err)
	}
}

// TestReadings checks the readings of single words: numbers and spellings.
func TestReadings(t *testing.T) {
	for _, tt := range []struct {
		word string
		want []string // some of its readings, each joined with spaces
	}{
		{"0", []string{"zero", "oh", "nought"}},
		{"13", []string{"thirteen"}},
		{"1,000", []string{"one thousand", "a thousand"}},
		{"1066", []string{"one thousand sixty six", "one thousand and sixty six", "ten sixty six"}},
		{"1905", []string{"one thousand nine hundred five", "nineteen oh five"}},
		{"1500", []string{"one thousand five hundred", "fifteen hundred"}},
		{"2005", []string{"two thousand five", "two thousand and five"}},
		{"2024", []string{"two thousand twenty four", "twenty twenty four"}},
		{"3000000", []string{"three million"}},
		{"1st", []string{"first"}},
		{"12th", []string{"twelfth"}},
		{"40th", []string{"fortieth"}},
		{"101st", []string{"one hundred first", "one hundred and first"}},
		{"6s", []string{"sixes"}},
		{"$1", []string{"one dollar"}},
		{"€20", []string{"twenty euros"}},
		{"£2.50", []string{"two pounds fifty", "two pounds and fifty pence", "two fifty"}},
		{"7:05", []string{"seven oh five"}},
		{"12345678901234", []string{"12345678901234"}},
		{"colourful", []string{"colorful"}},
		{"Neighbours", []string{"neighbors"}},
		{"organisation", []string{"organization"}},
		{"analysed", []string{"analyzed"}},
		{"centred", []string{"centered"}},
		{"cancelling", []string{"canceling"}},
		{"programme", []string{"program"}},
		{"four", []string{"four"}},
		{"your", []string{"your"}},
		{"e.g.", []string{"eg"}},
		{"'hello'", []string{"hello"}},
	} {
		var got []string
		for _, r := range englishReadings(tt.word) {
			got = append(got, strings.Join(r, " "))
		}
		for _, w := range tt.want {
			if !slices.Contains(got, w) {
				t.Errorf("%q: readings %q, want %q among them", tt.word, got, w)
			}
		}
	}
	if got := englishReadings("–"); got != nil {
		t.Errorf(`"–": readings %q, want none`, got)
	}
}

// TestLongTranscript checks that only the first maxTranscriptWords of a
// transcript are scored (D190).
func TestLongTranscript(t *testing.T) {
	transcript := "hello there " + strings.Repeat("word ", 5000)
	res, err := Words{}.Score("Hello there.", transcript, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Words) > maxTranscriptWords+2 || res.Score != 0 {
		t.Errorf("%d words in the diff, score %v; want at most %d, 0", len(res.Words), res.Score, maxTranscriptWords+2)
	}
}
