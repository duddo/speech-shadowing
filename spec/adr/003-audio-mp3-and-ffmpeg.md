# ADR 003 — Reference audio as MP3, processed with ffmpeg

Date: 2026-11-30 · Status: accepted · Decision: D72

## Context

Reference audio comes from TTS engines (D14) or author recordings in the
browser (D19). It must be trimmed and loudness-normalised (D52) and must play
in every browser learners may use, including older iPads and Safari at
school. Learner recordings arrive in whatever the browser produces
(WebM/Opus in Chrome and Firefox, MP4/AAC in Safari) and must be converted to
the format the STT engine expects.

## Why ffmpeg is a dependency

Go has no standard library support for decoding, processing or encoding
these formats. ffmpeg does all of it:
- converting learner recordings for the STT engine (FR-SCO-01);
- decoding browser recordings and TTS output;
- trimming silence and normalising loudness (D52);
- encoding the final MP3;
- measuring durations (for the recording limit, D33).

It runs as an external program called by the app. Native installs need the
`ffmpeg` package; the app's container image includes it.

## Options for the stored format

- **MP3**: plays everywhere. Encoded by LAME, included in standard Linux ffmpeg
  packages; patents expired in 2017. Speech in mono at 64 kbps is about
  8 KB/s. Adds about 25 ms of silence at the start (encoder delay) and is
  lossy.
- **Opus**: better quality at lower bitrates; poor support in older Safari
  versions.
- **AAC/M4A**: plays everywhere; ffmpeg's built-in AAC encoder is weaker than
  LAME.
- **Lossless (FLAC/WAV)**: no quality loss; about 4× the size or more; FLAC
  doesn't play everywhere.

## Decision

Store reference audio as MP3 only. Keep the processing lossless (TTS output
requested as WAV; trimming and normalising on lossless audio). Encode to MP3
as the last step.

## Consequences

- ffmpeg, with the LAME encoder, is a runtime dependency of the app.
- The MP3 encoder delay and the lossy encoding don't matter for v1. They would
  for future speak-along or timing-based pronunciation scoring: storing a
  lossless copy (FLAC) is listed as a future expansion.
