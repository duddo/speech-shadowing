# 07 — Non-functional requirements

Status: done

There are no hard targets (D13); the numbers below are soft goals, checked on
the v1 hardware (Intel N100, D67).

## Performance (D92)

- **NFR-PERF-01**: Pages and fragments: under 300 ms on the server, excluding
  speech engines.
- **NFR-PERF-02**: Scoring an attempt of up to 10 s of speech: result within
  10 s, with no queue.
- **NFR-PERF-03**: TTS for one segment: ready within 30 s.
- **NFR-PERF-04**: Before choosing a model (D59, D60), measure NFR-PERF-02 and
  03 on the v1 hardware; prefer a smaller model if a larger one misses them.
- **NFR-PERF-05**: Measuring (D96): the admin "Test" buttons show elapsed time;
  every transcription and TTS job logs its duration and audio length, with no
  personal data.

## Capacity

- **NFR-CAP-01**: Designed for tens of learners (D13), a handful of authors,
  one server instance.
- **NFR-CAP-02**: At most 2 transcriptions at once; others wait up to 30 s
  (D73).
- **NFR-CAP-03**: Uploads are limited to 5 MB per recording (D94). Larger
  uploads are rejected before processing.

## Privacy

- **NFR-PRIV-01**: Data stored, and for how long:

  | Data | Kept | Deleted |
  |------|------|---------|
  | Learner nickname, token hash, last activity | While active | Forget me (D22) or 12 months inactive (D42) |
  | Attempts (score, time, title/text copies) | With the learner | With the learner |
  | Learner recordings | Never stored (D3) | Right after scoring, also on errors (FR-SCO-02) |
  | Transcripts | Never stored (D15) | After the response |
  | Account email, role, sessions, sign-in links | While the account exists | Sessions and links when expired; everything when the admin deletes a revoked account (D128) |
  | Reference audio by authors | With the segment | With the segment |

- **NFR-PRIV-02**: No analytics, tracking or advertising of any kind.
- **NFR-PRIV-03**: No external resources in pages: htmx, the stylesheet, fonts
  and scripts are served by the app itself. Loading e.g. fonts from a CDN
  sends visitors' IP addresses to a third party.
- **NFR-PRIV-04**: Logs contain no IP addresses, nicknames or emails (D93).
- **NFR-PRIV-05**: Third parties that may see personal data: Cloudflare
  (all traffic, until the public stage, D152) and the SMTP provider (account
  emails). Speech engines run on servers we control (D153). The privacy
  notes list them (D157).
- **NFR-PRIV-06**: Cookies are technical only: `learner`, `session`, `lang`.
  No consent banner (D151).

## Security

- **NFR-SEC-01**: HTTPS only, provided by the edge (D69). Cookies are
  `Secure`, `HttpOnly`, `SameSite=Lax` (`lang` may be readable by scripts).
- **NFR-SEC-02**: Secrets (tokens, sessions, links, setup secret) have at least
  128 bits of randomness from a cryptographic source and are compared in
  constant time. Stored secrets are kept only as hashes (D78); the setup
  secret is never stored, only kept in memory (D57).
- **NFR-SEC-03**: CSRF: `Origin` / `Sec-Fetch-Site` check on every POST (D83).
- **NFR-SEC-04**: HTML is generated only through `html/template`, which
  escapes output. No user content is ever inserted as raw HTML.
- **NFR-SEC-05**: Response headers: a Content-Security-Policy allowing scripts
  and styles only from the site itself (no inline scripts);
  `Referrer-Policy: same-origin` (sign-in links carry tokens in the URL, D99,
  D148);
  `X-Content-Type-Options: nosniff`; `X-Frame-Options: DENY`;
  `Strict-Transport-Security: max-age=31536000` (D189).
  Watch out (D138): the policy must allow `media-src 'self' blob:`, or the
  learner can't play back their own recording (FR-PRA-13); it also allows
  `media-src data:`, for the admin's voice test (D174); and htmx and the
  waveform code must not inject styles at run time (turn off htmx's
  `includeIndicatorStyles`; pick or configure the waveform code
  accordingly).
- **NFR-SEC-06**: Every route checks permissions on the server: role, and
  ownership for exercises (D20). Hidden buttons are not a protection.
- **NFR-SEC-07**: Uploads: size limit (NFR-CAP-03); audio is decoded only by
  ffmpeg, with a time limit (D118); temporary files have random names inside
  `tmp/`.
- **NFR-SEC-08**: The SMTP password and engine API keys are stored in the
  database in readable form (they must be sent to the provider, D119). The
  data directory must be readable only by the app's user.
- **NFR-SEC-09**: Few dependencies; each new one needs a reason.

## Reliability

- **NFR-REL-01**: SQLite in WAL mode with a busy timeout (ADR 002).
- **NFR-REL-02**: A failed TTS job is retried once automatically, then marked
  `failed` for the author (FR-AUT-08, D94).
- **NFR-REL-03**: An attempt either completes or leaves no trace: no partial
  attempts, no leftover files.
- **NFR-REL-04**: `/health` reports app and database status (06.02).

## Accessibility (D97)

- **NFR-ACC-01**: Aim for WCAG 2.1 level AA (the W3C Web Content Accessibility
  Guidelines), without a formal audit. The About page says so.
- **NFR-ACC-02**: Everything works with the keyboard, including recording.
- **NFR-ACC-03**: Colour is never the only signal (06.03).
- **NFR-ACC-04**: Recording state and scores are announced to screen readers
  (ARIA live regions).
- **NFR-ACC-05**: Every form field has a label.

## Browser and device support (D98)

- **NFR-BRW-01**: The current and previous major versions of Chrome, Edge,
  Firefox and Safari, on desktop and mobile; Safari on iOS/iPadOS 16 or
  later; Chromebooks (common in schools).
- **NFR-BRW-02**: A microphone is required to practise. Without one, the
  catalogue and listening still work.
- **NFR-BRW-03**: Layout works from phone width (about 400 px) to desktop.
- **NFR-BRW-04**: Testing is manual: a short checklist covering the practice
  loop and authoring, sent to testers, who report their device and browser
  with their feedback. The checklist is a deliverable of 08.

## Maintainability

- **NFR-MNT-01**: Go code, comments, identifiers and commit messages in
  English. UI texts in message files (FR-I18N-08).
- **NFR-MNT-02**: Tests are lean (D95): few, readable, covering the core and
  only where they're worth it; no coverage targets. The core: normalisation
  and scoring (FR-SCO), permissions (NFR-SEC-06), the attempt flow. Details
  in 08.
- **NFR-MNT-03**: The executable reports its version (06.04).
