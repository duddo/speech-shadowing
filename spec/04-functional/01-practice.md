# 04.01 — Practice (PRA)

Status: done

Covers journey L3.

## Exercise view

- **FR-PRA-00**: Opening a published exercise shows its title, description and
  a "Start exercise" button. For a new visitor, Start also creates the
  learner (D46, FR-LRN-02). For a visitor without a learner, one line under
  Start says that starting keeps their progress on this browser for 12
  months, using a cookie, with a link to About (D151).
- **FR-PRA-01**: After Start, the exercise shows its first segment and the
  position, e.g. "3 / 8".
- **FR-PRA-02**: The learner moves through the segments with previous and next
  only (D24). Next is always enabled: attempting a segment is not required.
- **FR-PRA-03**: A segment must always show its reference text (D31).

## Listening

- **FR-PRA-04**: The learner must be able to play, pause and replay the
  reference audio any number of times, with a waveform and progress shown.
  When the audio comes from TTS, the player shows "Synthetic voice" (D154).
- **FR-PRA-05**: The learner must be able to switch playback between 1× and
  0.75× (D32).

## Recording

- **FR-PRA-06**: Recording starts and stops by clicking one button (D23).
  Reference audio playback stops when recording starts.
- **FR-PRA-07**: Microphone permission is requested on the first recording. If
  it is denied, the app shows a short note saying the microphone is blocked
  and how to allow it in the browser's site settings, then reload the page.
  Browsers don't ask again once it is denied, so there is no button (D34,
  D137).
- **FR-PRA-08**: A recording must stop automatically at 3× the reference audio
  length, but never before 5 s, rounded up to the next multiple of 5 s: e.g.
  10 s, 15 s, 20 s (D33, D133, D199).
- **FR-PRA-09**: A recording shorter than 0.5 s, or silent, must not be
  submitted; the learner is told to try again. The server checks the same
  limits after converting the recording: it rejects one longer than the limit
  plus 1 s, or shorter than 0.5 s once silence is trimmed, with the same
  "too short" message (D132).
- **FR-PRA-10**: When the recording stops, it is submitted automatically.

## Feedback

- **FR-PRA-11**: While the recording is being scored, the app must show a
  "scoring" state. The learner cannot start another recording until it
  finishes.
- **FR-PRA-12**: The result must show the score and the reference text with
  the word diff: what was heard under each wrong word, and extra words in
  place (D24, D106, D204). The transcript is not shown separately. Below, the
  result says what to fix (06.03 S3). Details of the diff in SCO.
- **FR-PRA-13**: The learner may play back their own recording during the
  current view. It lives only in the browser and is gone when they leave the
  segment (D3).
- **FR-PRA-14**: From the result, the learner can retry or go to the next
  segment.

## Summary

- **FR-PRA-15**: Moving past the last segment shows a summary (D24): each
  segment with the learner's best score, or "not attempted". From the summary
  the learner can restart the exercise or go back to the catalogue.

## Errors

- **FR-PRA-16**: If scoring fails (network, server), the app must show an error
  and let the learner retry. Retry sends the same recording again, still
  held in the browser; the learner can also record a new take (D144). A
  failed scoring does not create an attempt.
