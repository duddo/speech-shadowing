# ADR 009 — Scoring: word alignment over readings

Date: 2026-12-07 · Status: accepted · Decisions: D35, D36, D107, D108, D185

For teachers, the same in plain words: [How scoring works](../../docs/scoring.md).

## Context

v1 checks only that the right words were said (D6). The score is
1 − word error rate, floored at 0 (D36, FR-SCO-08). Speech-to-text writes the
same speech in several ways: "5" or "five", "colour" or "color", "I'd" or
"I would" (D35). An ambiguous contraction must match any of its expansions:
"I'd" is "I would" or "I had" (D108). Expanded words count as words: "don't"
is two reference words (D107). The diff marks the words of the reference as
written (D107).

## Options

- **One canonical form per text, then a plain edit distance.** This is how
  speech recognition is usually evaluated, e.g. with Whisper's English
  normaliser. It is the simplest, but each written word gets one fixed form:
  "I'd" always becomes "I would", so "I had" counts as an error, against
  D108. A number gets one reading only, and turning spoken numbers back into
  digits is guesswork ("nineteen ninety" or "19 90"?).
- **Contract instead of expanding**: "he is" and "he has" both become
  "he's". This gives one form and meets D108, but "don't" counts as one word,
  against D107, and it doesn't help with numbers.
- **Readings, aligned over a graph.** Each written word has one or more
  readings, and the alignment chooses the reading that fits best. It meets
  D107 and D108 and lets numbers be read in several ways. It needs a little
  more code: the graph, and an edit distance that walks it.

## Decision

The third option. The scorer (`internal/scoring`) works in six steps.

1. **Written words.** Both texts are split on spaces, e.g. `I'd`, `go.`. These
   are the words the diff shows.
2. **Readings.** Each written word becomes one or more readings, each a list
   of plain words: lower case, no accents or punctuation, hyphens split,
   contractions expanded, numbers in words, British spelling made US
   (FR-SCO-05, 06; D185). `I'd` → `i would` or `i had`; `1990` →
   `nineteen ninety` or `one thousand nine hundred ninety`; `go.` → `go`. The
   usual reading comes first.
3. **A graph of readings (a word lattice).** Each text becomes a graph from a
   start node to an end node. Each written word adds a bundle of parallel
   paths, one per reading, one plain word per edge. Every path from start to
   end is one way of reading the whole text:

   ```
         ┌─ i ─► (1) ─ would ─┐
    (0) ─┤                    ├─► (3) ─ go ─► (4)       "I'd go."
         └─ i ─► (2) ─ had ───┘

    (0) ─ i ─► (1) ─ had ─► (2) ─ to ─► (3) ─ go ─► (4)  "I had to go"
   ```

   Nodes are numbered so that every edge goes forward (a topological order).
4. **Edit distance over the two graphs.** A table has one cell for each pair
   (reference node, transcript node): the fewest errors needed to get there.
   A cell is reached by one of three moves:
   - both texts advance one word: 0 if the words are the same, 1 if not (a
     substitution);
   - only the reference advances: a missed word (deletion), 1;
   - only the transcript advances: an extra word (insertion), 1.

   The table is filled in node order, so every move starts from a cell
   already filled. The last cell holds the errors of the best pair of
   readings. This is the Wagner–Fischer algorithm for edit distance, with "the
   previous word" replaced by "any node with an edge into this one". Where a
   graph forks, the cheaper branch wins on its own.
5. **Traceback.** Walking back from the last cell, each step picks a move
   that explains the cell's value. This gives the alignment, and with it the
   reading chosen for each written word. Here: `i`=`i`, `had`=`had`, `+to`,
   `go`=`go`. When moves tie, a match comes first, then an extra word, a
   substitution, a missed word, so that extra words show after the word they
   follow.
6. **Score and diff.** Score = max(0, 1 − errors / reference words), counting
   the reference words of the chosen reading: 1 − 1/3 here. Each plain word
   knows the written word it came from, so the diff marks written words
   (D107, D185): `I'd` matched, `to` extra, `go.` matched.

The table has (reference nodes × transcript nodes) cells: about 0.3 ms for a
44-word reference against a 160-word transcript.

## Consequences

- D107 and D108 both hold, and numbers can be read in each usual way.
- About 60 lines of code more than a plain edit distance: the graph, and an
  edit distance and traceback that walk it.
- Normalisation only ever adds matches, so scoring is lenient, e.g. "its" =
  "it's". This suits learners (D35).
- Another language needs its own readings function (FR-SCO-07). A
  pronunciation scorer can replace this one behind the interface (FR-SCO-04).

## References

- V. I. Levenshtein, "Binary codes capable of correcting deletions,
  insertions, and reversals", *Soviet Physics Doklady* 10(8), 1966. The edit
  distance.
- R. A. Wagner and M. J. Fischer, "The string-to-string correction problem",
  *Journal of the ACM* 21(1), 1974. The table and the traceback.
- NIST Speech Recognition Scoring Toolkit (SCTK), `sclite`,
  <https://github.com/usnistgov/SCTK>. The standard word error rate tool. Its
  references may hold alternatives, e.g. `{ he is / he has }`, and the
  alignment picks whichever fits best: the precedent for readings.
- M. Mohri, "Edit-distance of weighted automata", *CIAA 2002*, LNCS 2608. The
  general theory of edit distance between graphs (automata) like these.
- C. Lee, C. Grasso and M. F. Sharlow, "Multiple sequence alignment using
  partial order graphs", *Bioinformatics* 18(3), 2002. The same table-filling
  over a graph in topological order, in biology.
- OpenAI Whisper, English text normaliser,
  <https://github.com/openai/whisper/tree/main/whisper/normalizers>. The
  one-canonical-form approach (option 1), and a source of the kinds of
  British and US spellings to cover.
