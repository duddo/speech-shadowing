# 02 — Core concepts and glossary

Status: done

## Domain model

```mermaid
erDiagram
    LANGUAGE ||--o{ EXERCISE : "is in"
    ACCOUNT ||--o{ EXERCISE : authors
    EXERCISE ||--|{ SEGMENT : "contains (ordered)"
    SEGMENT ||--|| REFERENCE_AUDIO : has
    LEARNER ||--o{ ATTEMPT : makes
    SEGMENT ||--o{ ATTEMPT : "is practised in"
```

## Entities

- **Language**: a target language, identified by a code. v1 has only `en`
  (D2). Adding a language needs language-specific code (normalisation, FR-SCO)
  and configuration, but no redesign (D81).
- **Exercise**: a titled, ordered set of segments in one language, made by one
  author. E.g. a dialogue, a song, a short story. Has a status (D16):
  - `draft`: visible only to its author (and the admin). Editable (D18).
  - `published`: visible to every learner. Not editable.
  - Publish: draft → published. Unpublish (retire): published → draft.
    Learners' past scores on it stay in their history.
  - Managed by its author, or by the admin (D20).
  - A draft can be deleted, along with its segments (D21).
- **Segment**: the unit of practice. A short reference text (a sentence or
  phrase) plus its reference audio. No translations or notes in v1 (D17).
- **Reference audio**: the audio a learner shadows (D14). Its source is one of:
  - `tts`: generated server-side from the reference text when the segment is
    created. This is the default.
  - `author`: recorded by the author in the browser, replacing the TTS audio.
    No file upload (D19).
- **Learner**: an anonymous practising identity: a nickname plus a browser
  token (D8). Can "forget me", which deletes the learner and all their
  attempts (D22).
- **Account**: an author or admin, identified by email and signed in by magic
  link (D12). Has a role: `author` or `admin` (D5).
- **Attempt**: one learner recording of one segment, scored. Only the score, the
  timestamp and a copy of the exercise title and segment text (D77) are
  stored. The recording is deleted after scoring (D3). The transcript is sent
  to the client inside the word diff, then discarded (D15, D106).
- **Score**: a value from 0 to 1 for how closely the transcript matches the
  reference text (D6). The scorer is swappable, for future pronunciation
  scoring.

## Derived concepts (computed, not stored)

- **Progress**: per learner, the best score per segment and the attempt
  history (D10). Attempts on deleted content stay in the history, shown as
  "no longer available" (D21). Attempts on unpublished exercises stay too.

## Glossary

- **Shadowing**: listening to native speech and repeating it right away,
  imitating it.
- **Transcript**: the text that speech-to-text produces from a learner's
  recording. Shown once, as the heard words in the word diff; never stored
  (D15, D106).
- **TTS**: text-to-speech; generates reference audio from the reference text.
- **Authoring**: the mode in which an author creates and edits exercises.
