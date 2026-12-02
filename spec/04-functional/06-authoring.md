# 04.06 — Authoring (AUT)

Status: done

Covers journeys A2–A4 and AD2 (D14, D16, D18–D21, D47–D49). Limits are
configurable; defaults in appendix A (D50).

## Author area

- **FR-AUT-01**: Signed-in authors have a "My exercises" area listing their
  exercises with status (draft or published) and segment count. The admin
  sees every exercise, with its author (D20).
- **FR-AUT-02**: From there the author can create an exercise, open one to
  edit, publish, unpublish or delete.

## Exercise

- **FR-AUT-03**: An exercise has a title (required, at most 100 characters),
  a description (optional, at most 500) and a TTS voice (FR-AUT-10). Its
  language is `en`, fixed in v1 and not shown (D2).
- **FR-AUT-04**: "New exercise" opens a form with title, description and
  voice (default: British female). Saving creates the exercise as a draft
  (D16) and opens the editor (D120).
- **FR-AUT-05**: Only drafts can be edited (D18). A published exercise shows
  an "Unpublish to edit" action.

## Segments

- **FR-AUT-06**: The author adds segments one at a time by typing the
  reference text: at most 200 characters, about one or two sentences; at most
  50 segments per exercise. A text with no words after normalisation (FR-SCO,
  e.g. "…") is rejected on save with a "no words" error, like silent audio
  (FR-AUT-13, D110).
- **FR-AUT-07**: The author can edit a segment's text, delete a segment, and
  reorder segments (move up and down).

## Reference audio: TTS

- **FR-AUT-08**: When a segment is saved with new or changed text, the server
  generates TTS audio for it (D14). Until it's ready the segment shows
  "generating"; on failure it shows an error and a "retry" action.
  While a segment is generating, its text, recording and audio source can't
  be changed; the server refuses such requests with `409` (D115). The same holds for the
  exercise's voice while any of its segments is generating.
- **FR-AUT-09**: The author can play the reference audio of each segment.
- **FR-AUT-10**: The author chooses one voice per exercise (D47): British
  female, British male, American female, American male.

  Changing the voice of a draft regenerates the TTS audio of every segment
  that doesn't have an author recording.

## Reference audio: author recording

- **FR-AUT-11**: The author can record their own version in the browser (D19),
  play it back, then either keep it (it replaces the TTS audio) or discard
  it. Max length 30 s. This is also possible when TTS has failed (D116).
- **FR-AUT-12**: The author can return a segment to TTS audio, discarding their
  recording.
- **FR-AUT-13**: All reference audio, both kept author recordings and TTS
  output, is processed on the server: leading and trailing silence are
  trimmed, and loudness is normalised (D52). If nothing is left after
  trimming, the audio is rejected: an author recording is not kept and shows
  a "no speech" error; TTS output marks the segment `failed` (D110).
  TTS output is saved with an "AI-generated" metadata tag in the MP3;
  author recordings are not (D154).
- **FR-AUT-14**: Before the author edits the text of a segment that has an
  author recording, the app warns that the recording will be discarded. On
  save, TTS is generated again (D48).

## Lifecycle

- **FR-AUT-15**: Publishing requires at least one segment, and every segment's
  audio to be ready.
- **FR-AUT-16**: Unpublishing and deleting ask for confirmation in the page.
  Deleting is possible only for drafts (D21).

## Preview

- **FR-AUT-17**: A draft can be practised by its author and the admin, through
  the normal practice flow, including Start, which creates a learner if
  missing (D130). Attempts are scored and shown but not stored (D49), so the
  summary doesn't include them. On a published exercise, "Preview" is normal
  practice as a learner, and attempts are stored.
