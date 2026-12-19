# 05 — Architecture

Status: done

Reasoning behind the main technical choices is in `adr/`. Choices are driven by: tens of
users (D13), no learner voice sent to third parties (D3, D153),
low cost, simplicity, and the freedom to try different speech engines.

## Components

```mermaid
flowchart LR
    B[Browser<br/>HTML + htmx] -->|HTTPS| E[Edge<br/>Cloudflare Tunnel]
    E --> A[App server<br/>Go executable]
    A --> DB[(SQLite)]
    A --> FS[(Audio files)]
    A -->|engine adapter| STT[STT engine<br/>e.g. a whisper server]
    A -->|engine adapter| TTS[TTS engines<br/>e.g. Kokoro]
    A -->|SMTP| M[Email provider]
```

- **Browser**: pages rendered by the server, made interactive with htmx (D58).
  Audio recording, playback, slow speed and waveform need a small amount of
  plain JavaScript; no SPA framework.
- **Edge**: for the testers and pilot stages, Cloudflare Tunnel in front of
  the owner's hardware (D61). It provides TLS and hides the home network.
  Before the public stage, TLS ends on a machine we control in the EU, e.g.
  a reverse proxy such as Caddy (D152).
- **App server (Go)**: one executable built on the standard library (`net/http`
  routing, `html/template`) (D58). It contains the HTTP handlers, pages, auth,
  business rules, scoring (FR-SCO), background jobs and the engine adapters.
  Templates, static files and translations are embedded in the executable.
  Audio is converted and processed with ffmpeg.
- **STT engine**: pluggable, chosen by the admin (D59). Default: a
  whisper-based server with `small.en`.
- **TTS engines**: pluggable, chosen by the admin (D60). v1 candidate: Kokoro.
- **Hardware target**: CPU only (D67). The v1 host is an Intel N100 with
  integrated graphics. Engine and model choices must be tested on it for
  speed.
- **Email provider**: any SMTP service, configured in the admin panel by
  host, port, security (STARTTLS or TLS, D145) and credentials. No lock-in.
  Not needed for setup (D74).

## Speech engines

- **Adapters**: the app talks to engines through two interfaces, `STT`
  (audio → text) and `TTS` (text + voice → audio). v1 has a single adapter
  for each: the **OpenAI-compatible HTTP API** (`/v1/audio/transcriptions`,
  `/v1/audio/speech`) (D63). Many self-hosted servers expose it, e.g.
  Speaches, Kokoro-FastAPI. Other protocols (e.g. Kyutai) are future
  expansions.
- Every engine must sit behind an OpenAI-compatible server.
- **Admin settings panel**: the admin configures the engines at runtime,
  stored in the database (D59, D60):
  - STT: endpoint, model, optional API key. No language setting: the adapter
    sends the exercise's language with each request (D126).
  - TTS: a mapping from each of the four voices (D47) to an endpoint + model
    + voice id + optional API key, e.g. all four on Kokoro (D64, D119).
  - API keys are sent as a Bearer token, for endpoints that need one.
  - Changing the mapping doesn't touch existing audio. A "regenerate all TTS"
    action regenerates every segment without an author recording (D64).
    Segments of published exercises keep their current audio until the new
    file is ready; if generation fails, the old audio stays and the failure
    is logged (D114).
  - A "test" button for each: transcribe a sample, or speak a sample sentence.
- **Timeouts**: every call to an engine, ffmpeg or the SMTP server has one
  time limit, 60 s by default (D118). A timeout counts as a failure: scoring
  shows the error state (FR-PRA-16); TTS uses its retry, then `failed`.
- **Privacy note**: an adapter can point to a cloud service. For STT that would
  send learner voices to a third party, so cloud STT endpoints are not
  allowed (D153). The panel says so next to the STT endpoint.

## Key flows

- **Attempt (synchronous)**: browser uploads the recording → app converts it
  with ffmpeg → STT → scoring → store attempt → respond → delete files
  (FR-SCO-01, 02). At most N transcriptions run at once; extra requests wait
  in a queue with a timeout: N = 2, timeout 30 s, both configurable (D73).
- **TTS (asynchronous)**: saving a segment queues a TTS job; the segment shows
  "generating" until it's done (FR-AUT-08). The queue is the set of segments
  whose audio is `pending` (D79), so it survives a restart. One job runs at a
  time, alongside transcriptions, with no priority between them (D117).
- **Cleanup (scheduled)**: a daily job, at night (D202), deletes inactive
  learners (FR-LRN-11), expired magic links and sessions, stray temporary
  audio files, and reference audio files that no segment refers to (D113).
  A file counts as stray, or unreferenced, only when more than 24 hours old
  (D202).

## Storage

- **Database**: SQLite, one file. Enough for the expected load (D13). Schema in
  06. Driver: pure Go, `modernc.org/sqlite`, so the executable builds without
  a C toolchain (D71, ADR 002).
- **Reference audio**: files in a data directory, served by the app server.
  Stored as MP3, which plays in every browser. ffmpeg does all audio
  conversion and processing (D72, ADR 003).
- **Learner recordings**: temporary files only, deleted after scoring (D3).
- **Backups**: out of scope for this spec (D66).

## Configuration

- **Command-line flags**, with defaults: listen address and data directory.
  Nothing else is needed to start. No config file, no environment variables
  (D65, D75).
- **Admin settings panel** (database): everything else — public URL, SMTP
  settings, engines (above) and every appendix A parameter (D65, D74).

## Deployment (D62)

- The app must not depend on containers. Two supported ways:
  - **Native**: the Go executable as a system service (e.g. systemd), with
    ffmpeg installed; engines installed as their own services.
  - **Containers**: an OCI image for the app (executable + ffmpeg), engines in
    their own containers; run with Podman or Docker.
- The executable is self-contained except for ffmpeg and the engines, which it
  reaches by URL (D63).
- v1 hosting: the owner's hardware (Proxmox) behind Cloudflare Tunnel (D61).
  Cloudflare decrypts traffic at its edge; accepted for the testers and pilot
  stages. Cloudflare features that set cookies or inject scripts stay off
  (Bot Fight Mode, Web Analytics, Email Address Obfuscation, Rocket Loader).
  Before the public stage: dynamic DNS or a VPS relay, with TLS ending on our
  server (D69, D152).
- The client IP, needed only for rate limits (FR-ACC-05), comes from the
  `CF-Connecting-IP` header when present, otherwise from the connection. The
  header is always trusted (D125): faking it only gets around the per-IP
  limit, and only if the app is reachable without Cloudflare. The operator
  guide says not to expose the app's port directly.
- Environments: local development and production. No staging in v1.

## Known limits

- Whisper-style models tend to "correct" mispronounced words into the right
  ones, which makes scores generous. Acceptable for v1, which checks words
  only (D6). Better scoring is a future expansion.
- With Cloudflare Tunnel, Cloudflare decrypts all traffic at its edge,
  including learner recordings on their way to the server. Accepted until the
  public stage (D152).
- Nothing limits how many learners or attempts one client creates; the
  transcription queue bounds CPU use. Accepted for tens of users (D134).
