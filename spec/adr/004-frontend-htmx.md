# ADR 004 — Frontend: server-rendered HTML with htmx

Date: 2026-11-30 · Status: accepted · Decision: D58

## Context

The prototype used Nuxt 4 + Nuxt UI as a static SPA, with a Go/Gin JSON API.
The project is partly about learning Go; it has one maintainer; the UI is
simple (lists, forms, one practice screen); audio recording and playback
need some browser-side code anyway.

## Options

- **SPA (Nuxt/Vue)**: rich client state, component library. Two languages and
  two build chains (Node + Go). A JSON API to design and keep in sync with
  the client. i18n, routing and state handled twice (client and server
  rules).
- **Server-rendered HTML + htmx**: Go renders pages with `html/template`; htmx
  swaps page fragments on clicks and form submits. One language for almost
  everything; no Node build; validation, permissions and i18n live in one
  place. Less suited to heavy client-side interaction.
- **Plain server-rendered HTML, no htmx**: simplest, but full page reloads for
  every action (e.g. reordering segments, scoring results).

## Decision

Server-rendered HTML with Go `html/template` and htmx. Plain JavaScript only
where the browser must act on its own: audio recording (MediaRecorder),
playback and speed, waveform. Nuxt is dropped. Backend routing uses the
standard library `net/http`, not Gin.

## Consequences

- The server returns HTML (pages and fragments), not JSON, for the UI. The
  contracts in 06 describe routes and fragments rather than a JSON API.
- Uploading a recording and showing the score is a form post with an audio
  blob, returning a result fragment. This needs a few lines of JavaScript.
- The waveform needs a small library usable without a build step (e.g.
  wavesurfer.js as a plain script), or a simple canvas drawing.
- i18n is done on the server (06, FR-I18N).
- Templates and static files are embedded in the executable (D62).
