# 04.02 — Scoring (SCO)

Status: done

Covers how an attempt is turned into a score (D6, D15).

## Pipeline

- **FR-SCO-01**: The server receives the recording, converts it to the format
  the speech-to-text engine needs, transcribes it in the exercise's language,
  scores it, stores the attempt (score + timestamp), returns the score and the
  word diff with the heard words (D106), and deletes the recording (D3, D15).
- **FR-SCO-02**: The recording and any converted copies must be deleted in
  every case, including on errors.
- **FR-SCO-03**: The reference text must not be given to the speech-to-text
  engine as a hint or prompt. Otherwise it biases the transcript towards the
  expected words and inflates scores.
- **FR-SCO-04**: The scorer must sit behind an interface (input: reference
  text, transcript, language; output: score and word diff), so that a
  pronunciation scorer can replace it later (D6).

## Normalisation

Applied to both the reference text and the transcript before comparing.

- **FR-SCO-05**: Lowercase; remove punctuation; collapse whitespace.
- **FR-SCO-06**: Treat equivalent forms as equal (D35):
  - numbers: "5" = "five", "1990" = "nineteen ninety";
  - contractions: "don't" = "do not", "I'm" = "I am";
  - British and US spelling: "colour" = "color";
  - hyphens: "well-known" = "well known";
  - short forms: "OK" = "okay", "Mr" = "mister", "Mrs" = "missus",
    "Dr" = "doctor", "St" = "saint" or "street" (D205).

  An ambiguous contraction matches any of its expansions: "he's" = "he is"
  or "he has", "I'd" = "I would" or "I had" (D108).

  D185 lists the forms covered and adds accents: "café" = "cafe".
- **FR-SCO-07**: Normalisation is language-specific: v1 implements English
  only (D2).

## Score

- **FR-SCO-08**: Compare at word level (D36). Align the reference words with
  the transcript words (word-level edit distance) and compute
  `score = max(0, 1 − (substitutions + deletions + insertions) / reference word count)`.
  Everything is counted on normalised words: "don't" counts as two reference
  words, "do not" (D107). How the alignment works: ADR 009.
- **FR-SCO-09**: The score is shown as a whole percentage, rounded down, so
  100 % appears only for a perfect score. The colour comes from the percentage
  shown (D37, D109):
  - 0–33 %: red;
  - 34–66 %: yellow;
  - 67–100 %: green.

  At 100 % the word "Perfect" is shown, in the UI language.

## Word diff

- **FR-SCO-10**: The result returns the alignment, so the UI can show the
  reference text with each word marked as matched, wrong (with what was heard)
  or missed, plus any extra words that were heard.

  Each normalised word keeps a link to the original word it came from (e.g.
  "don't" → "do", "not"). The diff marks original words: an original word is
  matched only if all its normalised words match. What was heard is shown as
  the transcript's original words (D107). Details in D185.

## Errors

- **FR-SCO-11**: If the transcript is empty (nothing recognised), no attempt is
  stored, and the learner sees "Nothing recognised, try again" (D38).
