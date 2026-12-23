# How scoring works

For teachers and authors: what the score means, what counts as a mistake,
and how to write sentences that score fairly.

- [What the score measures](#what-the-score-measures)
- [How the score is worked out](#how-the-score-is-worked-out)
- [What the learner sees](#what-the-learner-sees)
- [What doesn't count as a mistake](#what-doesnt-count-as-a-mistake)
- [Limits](#limits)
- [Writing sentences that score fairly](#writing-sentences-that-score-fairly)

## What the score measures

The score says whether the learner **said the right words**, in the right
order. It doesn't judge pronunciation, rhythm or intonation: that may come
later.

When the learner stops recording, the app turns their voice into text with
a speech recognition engine on a server the site's operator runs, never a
cloud service. Then it compares that text, word by word, with the sentence.
The recording is deleted straight after.

## How the score is worked out

The app lines up the words it heard with the words of the sentence, in the
way that gives the fewest mistakes. Each of these is one mistake:

- a word said differently, e.g. "rain" for "rainy";
- a word left out;
- a word added, e.g. "really".

The score is 100 % minus the mistakes divided by the number of words in the
sentence. It never goes below 0 %, even if the learner adds many words.

The percentage is rounded down, so 100 % means every word was right, and the
learner then sees "Perfect". The score is coloured red, yellow or green:
by default red up to 33 %, yellow up to 66 %, green above. The admin can
change these limits.

An example, with the sentence **"I don't like rainy days."** It has six
words, because "don't" counts as two, "do not":

| The learner said | Mistakes | Score |
|------------------|----------|-------|
| I don't like rainy days | none | 100 % |
| I do not like rainy days | none | 100 % |
| I don't like rain days | "rain" for "rainy" | 83 % |
| I do like rainy days | "not" left out | 83 % |
| I really don't like rainy days | "really" added | 83 % |
| I like rainy days | "do" and "not" left out | 66 % |

For a whole exercise, the app takes the learner's best score on each
sentence and averages them. A sentence not tried yet counts as 0 %.

## What the learner sees

After each attempt the learner sees their score and the sentence, word by
word. Under each mistake there is what the app heard, a number and a word:

- said differently: "different", with what the app heard in a filled box;
- left out: "missing", with "?" in a dashed box;
- added: "added", shown where it was said, with "+" above it.

Below the sentence, a card for each number says what to fix, e.g. "Don't
skip 'the'. It goes before 'river'." When the score is in the red band (0 to
33 %), there are no cards: the learner is asked to listen again and retry.

Colour is never the only sign: every mark also has its own box and word.

## What doesn't count as a mistake

Speech recognition can write the same words in different ways. The app
treats these as the same, so the learner doesn't lose points for how the
text was written:

- **Capitals and punctuation**: "Hello, how are you?" = "hello how are you".
- **Short forms**: "don't" = "do not", "I'm" = "I am", "won't" = "will
  not". When a short form has two meanings, either is right: "he's" = "he
  is" or "he has", "I'd" = "I would" or "I had".
- **Numbers**: "5" = "five", "1990" = "nineteen ninety", "21st" = "twenty
  first", "50%" = "fifty percent", "$5" = "five dollars", "7:30" = "seven
  thirty", "1980s" = "nineteen eighties".
- **British and American spelling**: "colour" = "color", "favourite" =
  "favorite", "centre" = "center", "organise" = "organize", "travelled" =
  "traveled".
- **Hyphens**: "well-known" = "well known".
- **A few other forms**: "OK" = "okay", "Mr" = "mister", "Mrs" =
  "missus", "Dr" = "doctor", "St" = "saint" or "street".
- **Accents**: "café" = "cafe".

## Limits

- **The engine can mishear.** A word said well may come out wrong, e.g.
  with background noise or a poor microphone. A quiet room and a headset
  help.
- **The engine can be generous.** Speech recognition tends to guess the word
  the learner meant, so a badly pronounced word may still count as right.
  The score checks words, not pronunciation.
- **Words that sound the same**, e.g. "there" and "their", or "two" and
  "too": the engine picks one spelling from the context, and if it picks
  the other one, the word counts as wrong.
- **Some forms are not treated as the same yet**: "every day" and
  "everyday", "&" and "and".
- If the app recognises nothing, the attempt doesn't count: the learner is
  asked to try again.

## Writing sentences that score fairly

- Write numbers as you like: in figures or in words, both work.
- Write words the learner can read aloud: avoid symbols such as "&" and
  abbreviations such as "e.g." or "etc.".
- Rare names may be spelled differently by the engine: prefer common ones.
- In a short sentence each mistake weighs more: one mistake gives 75 % in a
  sentence of 4 words, 90 % in one of 10.

For developers, the algorithm and its sources are described in
[ADR 009](../spec/adr/009-scoring-word-alignment.md).
