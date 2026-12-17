// Package scoring compares what a learner said, the transcript, with the
// reference text of a segment: a score and a word diff (04.02 SCO).
//
// v1 checks words only (D6). Both texts are normalised (FR-SCO-05…07): each
// written word becomes one or more readings, each a list of plain words,
// e.g. "don't" → "do not", "1990" → "nineteen ninety" or "one thousand
// nine hundred ninety". The scorer aligns the two texts word by word,
// choosing for each written word the reading that fits best (D108), and
// counts the errors (FR-SCO-08, D36). The diff marks the written words of
// the reference (FR-SCO-10, D107).
//
// The algorithm, the options considered and its sources are described in
// spec/adr/009-scoring-word-alignment.md.
package scoring

import (
	"errors"
	"strings"
)

var (
	// ErrLanguage: there is no normalisation for the language (FR-SCO-07).
	ErrLanguage = errors.New("no scoring for this language")
	// ErrNothingRecognised: the transcript has no words (FR-SCO-11, D38).
	ErrNothingRecognised = errors.New("nothing recognised")
)

// Scorer compares a transcript with a reference text in a language, e.g.
// "en" (FR-SCO-04). It is an interface so that a pronunciation scorer can
// replace the word scorer later (D6).
type Scorer interface {
	Score(reference, transcript, language string) (Result, error)
}

// Result is a score and the diff that explains it.
type Result struct {
	Score float64 // 0 to 1
	Words []Word  // the reference's words in order, with the extra words heard in place
}

// Mark says what became of a word (FR-SCO-10, D87).
type Mark string

const (
	Matched Mark = "matched"
	Wrong   Mark = "wrong"  // said differently: Heard has what was heard
	Missed  Mark = "missed" // not said
	Extra   Mark = "extra"  // said, but not in the reference: a word of the transcript
)

// Word is one written word of the diff, e.g. "Don't," as in the text.
type Word struct {
	Text string // from the reference; for Extra, from the transcript
	Mark Mark
	// Heard: for Wrong, the transcript's words heard in its place, as
	// written. It is empty if they are shown with an earlier word already,
	// e.g. "1990" heard for "nineteen eighty" shows once.
	Heard string
}

// Words is the v1 scorer: it compares words (D6, D36).
type Words struct{}

// maxTranscriptWords is how many words of a transcript are scored (D190).
// The alignment takes time and memory in proportion to the reference's
// words times the transcript's, and the transcript comes from the STT
// engine: this bounds both. A segment has about a hundred words at most;
// past them, every word is an error anyway.
const maxTranscriptWords = 1000

// readers are the normalisations, by language (FR-SCO-07).
var readers = map[string]func(word string) [][]string{
	"en": englishReadings,
}

// Score scores transcript against reference: 1 − errors / reference words,
// at least 0, where errors are the substitutions, deletions and insertions
// of the best alignment, counted on normalised words (FR-SCO-08, D107).
func (Words) Score(reference, transcript, language string) (Result, error) {
	read, ok := readers[language]
	if !ok {
		return Result{}, ErrLanguage
	}
	if words := strings.Fields(transcript); len(words) > maxTranscriptWords {
		transcript = strings.Join(words[:maxTranscriptWords], " ")
	}
	ref, hyp := newText(reference, read), newText(transcript, read)
	if hyp.words == 0 {
		return Result{}, ErrNothingRecognised
	}
	ops := align(ref.lattice, hyp.lattice)
	var errs, words int
	for _, o := range ops {
		if o.ref != nil {
			words++
		}
		if o.kind != match {
			errs++
		}
	}
	res := Result{Words: diff(ref.tokens, hyp.tokens, ops)}
	if words > 0 {
		res.Score = max(0, 1-float64(errs)/float64(words))
	}
	return res, nil
}

// text is a text split into written words, the tokens, and its lattice of
// readings.
type text struct {
	tokens  []string
	words   int // tokens with at least one word
	lattice lattice
}

func newText(s string, read func(string) [][]string) text {
	t := text{tokens: strings.Fields(s), lattice: lattice{in: [][]edge{nil}}}
	for i, tok := range t.tokens {
		if readings := read(tok); len(readings) > 0 {
			t.lattice.add(i, readings)
			t.words++
		}
	}
	return t
}

// lattice holds the readings of a text as a graph: each path from the
// first node to the last is one way of reading the whole text, one word per
// edge. Nodes are numbered so that every edge goes to a higher number.
type lattice struct {
	in [][]edge // node → the edges that end in it
}

type edge struct {
	from  int    // the node it starts from
	word  string // a normalised word
	token int    // the written word it comes from
}

// add appends the readings of token, each a non-empty list of words, from
// the current last node to a new last node.
func (l *lattice) add(token int, readings [][]string) {
	start := len(l.in) - 1
	var lasts []edge // each reading's last edge, to the new last node
	for _, words := range readings {
		from := start
		for _, w := range words[:len(words)-1] {
			l.in = append(l.in, []edge{{from, w, token}})
			from = len(l.in) - 1
		}
		lasts = append(lasts, edge{from, words[len(words)-1], token})
	}
	l.in = append(l.in, lasts)
}

func (l lattice) last() int { return len(l.in) - 1 }

type opKind int

const (
	match opKind = iota
	substitute
	del    // a reference word not said
	insert // a transcript word not in the reference
)

// op is one step of an alignment: ref or hyp is nil for insert and del.
type op struct {
	kind     opKind
	ref, hyp *edge
}

// align returns the cheapest alignment of a path through ref with a path
// through hyp: the word-level edit distance, where each text may be read
// in any of its ways (D108). At equal cost the earlier readings are
// preferred, as they are listed in order of preference.
func align(ref, hyp lattice) []op {
	n, m := len(ref.in), len(hyp.in)
	cost := make([][]int, n)
	for u := range cost {
		cost[u] = make([]int, m)
	}
	// Every predecessor of (u, v) has a lower u, or the same u and a lower
	// v, so this order computes it first.
	for u := range n {
		for v := range m {
			if u == 0 && v == 0 {
				continue
			}
			best := -1
			try := func(c int) {
				if best < 0 || c < best {
					best = c
				}
			}
			for _, e := range ref.in[u] {
				for _, f := range hyp.in[v] {
					try(cost[e.from][f.from] + differ(e, f))
				}
				try(cost[e.from][v] + 1)
			}
			for _, f := range hyp.in[v] {
				try(cost[u][f.from] + 1)
			}
			cost[u][v] = best
		}
	}

	// Back from the end, along a step that gives each cost.
	var ops []op
	for u, v := ref.last(), hyp.last(); u > 0 || v > 0; {
		o, pu, pv := step(ref, hyp, cost, u, v)
		ops = append(ops, o)
		u, v = pu, pv
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops
}

// step returns the step into (u, v) that gives its cost, and where it comes
// from. At equal cost: a match, then an insertion, a substitution, a
// deletion. Going backwards, this puts extra words after the words they
// follow, e.g. "Yes [no] +no +no" rather than "+no +no Yes [no]".
func step(ref, hyp lattice, cost [][]int, u, v int) (op, int, int) {
	c := cost[u][v]
	for i := range ref.in[u] {
		for j := range hyp.in[v] {
			e, f := &ref.in[u][i], &hyp.in[v][j]
			if e.word == f.word && cost[e.from][f.from] == c {
				return op{kind: match, ref: e, hyp: f}, e.from, f.from
			}
		}
	}
	for j := range hyp.in[v] {
		if f := &hyp.in[v][j]; cost[u][f.from]+1 == c {
			return op{kind: insert, hyp: f}, u, f.from
		}
	}
	for i := range ref.in[u] {
		for j := range hyp.in[v] {
			e, f := &ref.in[u][i], &hyp.in[v][j]
			if e.word != f.word && cost[e.from][f.from]+1 == c {
				return op{kind: substitute, ref: e, hyp: f}, e.from, f.from
			}
		}
	}
	for i := range ref.in[u] {
		if e := &ref.in[u][i]; cost[e.from][v]+1 == c {
			return op{kind: del, ref: e}, e.from, v
		}
	}
	panic("scoring: no step gives the cost") // align computed each cost from a step
}

// differ is the cost of aligning two words: 0 if the same (match), 1 if not
// (substitute).
func differ(e, f edge) int {
	if e.word == f.word {
		return 0
	}
	return 1
}

// diff marks the reference's written words from the alignment of their
// normalised words (FR-SCO-10, D107):
//   - Matched: every normalised word matched, and nothing extra was heard
//     within the transcript words matched to it;
//   - Missed: none of its words was said;
//   - Wrong: anything else; Heard is the transcript words aligned with it.
//
// A transcript word whose normalised words are all insertions is Extra, in
// its place. A written word with no normalised words, e.g. "–", is Matched.
func diff(refTokens, hypTokens []string, ops []op) []Word {
	type refInfo struct {
		words, matched int
		heard          []int // transcript tokens aligned with it, in order
	}
	refs := make([]refInfo, len(refTokens))
	inserted := make([]int, len(hypTokens)) // per transcript token: its words not aligned
	aligned := make([]bool, len(hypTokens)) // per transcript token: any word aligned
	for _, o := range ops {
		if o.ref != nil {
			r := &refs[o.ref.token]
			r.words++
			if o.kind == match {
				r.matched++
			}
			if o.hyp != nil && (len(r.heard) == 0 || r.heard[len(r.heard)-1] != o.hyp.token) {
				r.heard = append(r.heard, o.hyp.token)
			}
		}
		if o.hyp != nil {
			if o.kind == insert {
				inserted[o.hyp.token]++
			} else {
				aligned[o.hyp.token] = true
			}
		}
	}

	var words []Word
	shown := make([]bool, len(hypTokens)) // shown as heard, or as extra
	next := 0                             // the next reference token to show
	showRefs := func(upTo int) {
		for ; next <= upTo; next++ {
			r := refs[next]
			w := Word{Text: refTokens[next], Mark: Matched}
			clean := r.matched == r.words
			for _, j := range r.heard {
				clean = clean && inserted[j] == 0
			}
			switch {
			case r.words > 0 && len(r.heard) == 0:
				w.Mark = Missed
			case !clean:
				w.Mark = Wrong
				var heard []string
				for _, j := range r.heard {
					if !shown[j] {
						heard = append(heard, hypTokens[j])
						shown[j] = true
					}
				}
				w.Heard = strings.Join(heard, " ")
			}
			words = append(words, w)
		}
	}
	for _, o := range ops {
		switch {
		case o.ref != nil:
			showRefs(o.ref.token)
		case !aligned[o.hyp.token] && !shown[o.hyp.token]:
			words = append(words, Word{Text: hypTokens[o.hyp.token], Mark: Extra})
			shown[o.hyp.token] = true
		}
	}
	showRefs(len(refTokens) - 1)
	return words
}
