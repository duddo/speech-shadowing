# ADR 005 — Speech engines behind the OpenAI-compatible API

Date: 2026-11-30 · Status: accepted · Decisions: D59, D60, D63, D64

## Context

The owner wants to compare STT and TTS engines and switch them from the admin
panel (D59, D60). Learner voices should not leave the server (D3), so engines
are self-hosted, on a CPU-only machine (D67). The prototype called
`whisper-cli` as a command.

## Options

- **One adapter per engine** (whisper.cpp server, Kyutai, a local command,
  ...): supports anything, but every new engine means new code, and the app
  ends up knowing many protocols.
- **Local command adapter** (run `whisper-cli`, `espeak-ng` with files): no
  server needed, but process handling, paths and output parsing differ per
  tool, and it ties the engine to the app's machine.
- **One generic adapter: the OpenAI-compatible HTTP API**
  (`/v1/audio/transcriptions`, `/v1/audio/speech`). It has become a de-facto
  standard: many self-hosted servers expose it (e.g. Speaches, Kokoro-FastAPI,
  whisper-based servers). Switching engines is a configuration change.
  Engines without it need a wrapper or must wait.

## Decision

v1 has a single adapter per direction, both speaking the OpenAI-compatible
API. The admin configures endpoint, model and voice ids. The TTS voices are
mapped one by one to an endpoint + voice id (D64).

## Consequences

- Minimal code; engines are swapped without a release.
- Engines with other protocols (e.g. Kyutai TTS) and the eSpeak-based Robot
  voice are future expansions.
- The endpoint could point to a cloud service. For STT that would send
  learner voices to a third party, so cloud STT endpoints are not allowed and
  the admin panel says so (D153).
- Different servers implement the API with small differences (supported
  formats, extra fields). The adapter should use only the common subset:
  multipart upload of a WAV file and plain-text response for STT; text +
  voice in, WAV out for TTS.
