package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/duddo/speech-shadowing/internal/scoring"
)

// TestFeedback checks the rules of the fix cards (06.03 S3, D204) on what
// the scorer returns. A card is written "number kind word", then /heard,
// >next or <previous.
func TestFeedback(t *testing.T) {
	for _, tt := range []struct{ reference, transcript, numbers, cards string }{
		{"See you soon.", "see you soon", "000", ""},
		{"I can't swim.", "I can swim", "010", "1 wrong can't /can"},
		{"We walk to school along the river.", "we walk to the school along river",
			"00010020", "1 extra the >school; 2 missed the >river"},
		{"We saw them on Sunday afternoons.", "we saw them", "000111", "1 missed on Sunday afternoons <them"},
		{"He is very, very happy.", "he is very happy", "00100", "1 missed very"},
		{"The cat sat on the mat.", "the the cat sat on on the mat", "10002000", "1 once The; 2 once on"},
		{"The cat sat down.", "the the the cat sat down", "110000", "1 once The"},
		{"He is very, very happy.", "he is very very very very happy", "0011000", "1 repeat very very"},
		{"I don’t know him.", "I don't don't know him", "01000", "1 once don’t"},
		{"We can swim here now.", "we can can't swim here now", "011000", "1 wrong can /can can't"},
		{"I do like this.", "I do don't like this", "01100", "1 wrong do /do don't"},
		{"We have one hundred five books here.", "we have 206 books here", "0010100", "1 wrong one hundred five"},
		{"Come here.", "come here please", "001", "1 extra please <here"},
		{"Stop – go now.", "now", "1010", "1 missed Stop go >now"},
		{"It was nineteen eighty then.", "it was 1990 then", "00010", "1 wrong eighty"},
	} {
		result, err := scoring.Words{}.Score(tt.reference, tt.transcript, "en")
		if err != nil {
			t.Fatal(err)
		}
		views, cards := feedback(result.Words)
		var numbers strings.Builder
		for _, v := range views {
			fmt.Fprint(&numbers, v.Number)
		}
		var got []string
		for _, c := range cards {
			s := fmt.Sprintf("%d %s %s", c.Number, c.Kind, c.Word)
			switch {
			case c.Heard != "":
				s += " /" + c.Heard
			case c.Next != "" && c.After:
				s += " <" + c.Next
			case c.Next != "":
				s += " >" + c.Next
			}
			got = append(got, s)
		}
		if numbers.String() != tt.numbers || strings.Join(got, "; ") != tt.cards {
			t.Errorf("%q heard as %q:\n got %s %q\nwant %s %q", tt.reference, tt.transcript,
				numbers.String(), strings.Join(got, "; "), tt.numbers, tt.cards)
		}
	}
}

// TestFeedbackSharedHeard checks that words for which one thing was heard
// share a card.
func TestFeedbackSharedHeard(t *testing.T) {
	views, cards := feedback([]scoring.Word{
		{Text: "nineteen", Mark: scoring.Wrong, Heard: "90"},
		{Text: "eighty.", Mark: scoring.Wrong},
	})
	if views[0].Number != 1 || views[1].Number != 1 || len(cards) != 1 || cards[0].Word != "nineteen eighty" {
		t.Errorf("views %+v, cards %+v; want one card for both words", views, cards)
	}
}
