# 08 — Delivery plan

Status: done

How the spec is turned into code by implementing agents.

## Starting point (D100)

The prototype (tag `v0.1.0-prototype`) uses a different stack: Gin, Nuxt,
CGO SQLite. v1 starts fresh, in a new layout; the prototype stays in git
history and its tag. Only the idea and the lessons carry over.

Repository layout:

```
cmd/speech-shadowing/     main: commands and flags (06.04)
internal/                 app packages (structure up to the implementer)
internal/migrations/      SQL migrations, embedded (06.01)
internal/web/templates/   html/template files
internal/web/static/      htmx, stylesheet, our CSS and JS, embedded
internal/web/i18n/        message files, one per language (FR-I18N-08)
internal/web/content/     About and author terms texts, one file per language (D193)
deploy/                   install.sh, systemd unit, Containerfile, compose example
.github/workflows/        CI, nightly tests and release (T04, T05, T25, T26)
docs/                     operator guide, tester checklist, scoring for teachers
spec/                     this spec
```

Go can embed files only from a package's own folder or below, so
`internal/migrations/` and `internal/web/` each hold a small Go file that
embeds their contents (D136).

`backend/`, `frontend/`, `.vscode/`, `api.http`, `init-db.http`, the old
`Dockerfile` and `.dockerignore` are removed in T01.

## Rules for implementing agents

- **R1**: The spec is the input. Each task names the sections it implements.
- **R2**: If the spec is unclear, contradictory or missing something, stop and
  ask the owner. Don't invent product behaviour.
- **R3**: A deliberate deviation from the spec needs the owner's approval and
  a new row in `decisions.md`.
- **R4**: Code in the spec is a v1 baseline (D82); after the task, the code is
  the source of truth.
- **R5**: Tests are lean (D95): the core, and where they're worth it.
- **R6**: A new dependency needs a reason in the pull request (NFR-SEC-09),
  and an entry in `NOTICE` if it is bundled in the executable or the image
  (D140).
- **R7**: One task = one branch = one pull request, reviewed by the owner
  (D104).

## Definition of done (every task)

- CI passes (T04): build, `go vet`, `go test ./...`.
- If the task touches what the integration tests cover (D209), they pass
  locally: `go test -tags integration ./...`.
- The acceptance criteria of the task are met and checked by hand where
  needed.
- UI texts exist in Italian and English.
- No personal data in logs (D93).
- The PR description lists the spec references and any open points.

## Milestones

Milestones follow the rollout stages (D1).

| Milestone | Outcome | Enables | Status |
|-----------|---------|---------|--------|
| M0 Foundations | The skeleton runs and deploys | — | done |
| M1 Content | The admin can create exercises with TTS | — | done |
| M2 Practice | Learners can practise and see progress | Testers stage | done |
| M3 Authors | The admin invites authors who create content | Pilot (teacher) | done |
| M4 Public | Privacy review applied, polish from feedback | Public | in progress |

Owner prerequisites, not agent tasks:

- Before minors use the app, testers included: DPIA, record of processing,
  data-breach procedure (D158); final privacy notes (D157).
- Before the pilot: the school's data protection officer is consulted (O2);
  privacy notes and author terms reviewed by a lawyer (O3).

## Tasks

Each task lists scope (spec references) and acceptance criteria (AC).

### M0 — Foundations

- **T01 Skeleton**: new layout; `serve`, `version`, `help`; flags (06.04);
  slog logging; graceful shutdown (D89); embedded static files; base layout
  and the classless stylesheet (D90); security headers (NFR-SEC-05); CSRF
  check (D83); `/health`; a `NOTICE` file listing every bundled third-party
  part with its licence text (D140).
  AC: the server starts with defaults, serves an empty home page, passes the
  header checks, stops cleanly on `SIGTERM`.
- **T02 Database**: SQLite with `modernc.org/sqlite` (ADR 002), WAL, foreign
  keys, busy timeout; migrations with `user_version`; the v1 schema (06.01);
  `tmp/` emptied at start.
  AC: a new data directory gets the full schema; restarting applies nothing
  twice.
- **T03 i18n**: message files, `Accept-Language` default, `lang` cookie and
  switch with `return` field (FR-I18N, D45, D99); locale formatting.
  AC: the home page renders in both languages; the switch keeps the current
  page; no cookie without a switch.
- **T04 CI**: GitHub Actions on every pull request and on pushes to `main`:
  build, `go vet`, `go test ./...` (D101, D160). The integration tests run
  every night instead (T25, D209).
  AC: a failing test marks the PR red.
- **T05 Release and packaging**: on a version tag, GitHub Actions builds the
  executable without CGO for Linux amd64 and arm64, publishes a GitHub
  Release with the binaries and SHA-256 checksums, and pushes a container
  image (app + ffmpeg) to GitHub's container registry (D101). The image comes
  from a minimal `deploy/Containerfile`; it installs ffmpeg from the
  distribution's standard package, with its licence files (D105, D161).
  AC: pushing tag `v0.0.1-test` produces a release with binaries, checksums
  and an image that runs (D162).
- **T06 Native install script**: `deploy/install.sh`, meant for
  `curl -fsSL <url> | bash` (D102). It:
  - detects the architecture and downloads the latest (or a given) release;
  - verifies the SHA-256 checksum;
  - installs the executable to `/usr/local/bin`;
  - installs ffmpeg with the system package manager (apt, dnf, pacman,
    zypper), or stops with a clear message;
  - checks that this ffmpeg can encode MP3 (LAME) and decode AAC (Safari
    recordings), and stops with a clear message if not. Some distributions
    ship a reduced build, e.g. Fedora's `ffmpeg-free` (D138);
  - creates a `speech-shadowing` system user and `/var/lib/speech-shadowing`
    (readable only by that user, NFR-SEC-08);
  - installs and enables its own systemd unit, `deploy/speech-shadowing.service`;
  - prints how to read the setup path (`journalctl -u speech-shadowing`).

  Running it again upgrades in place and keeps the data. It doesn't install
  speech engines (see the operator guide).
  AC: on a clean Debian and a clean Fedora machine, one command gives a
  running service; a second run upgrades it.
- **T07 Container and engines example**: a compose example with the app and
  OpenAI-compatible STT and TTS servers. It uses T05's image and extends its
  Containerfile if needed (D161).
  AC: `podman compose up` gives a working app with engines.
- **T08 Docs**: `README.md` (D103): what the app is, status badges (CI,
  latest release, licence, Go version), quick install (the script, and the
  container), links to the operator guide and the spec; the screenshot comes
  in T17 (D166).
  The README also shows the two-step alternative to `curl | bash`: download
  the script, read it, then run it.
  Operator guide in `docs/`, covering what works so far (D167): install
  (native, container), flags, upgrade. It warns not to expose the app's port
  directly, only through the edge: the app trusts `CF-Connecting-IP` (D125).
  It lists the Cloudflare features to keep off: Bot Fight Mode, Web
  Analytics, Email Address Obfuscation, Rocket Loader (D152).
  AC: the owner approves; following the guide on a clean machine works.

### M1 — Content

- **T09 Setup and sessions**: setup mode, secret per start, setup page, admin
  created and signed in (FR-ACC-15…18, D74); account sessions, sign-out and
  the role checks on routes (FR-ACC-09, 10; D121); the operator guide's
  setup section (D167).
  AC: before setup every page shows "setup in progress"; after it, the setup
  URL is a 404; admin pages need the admin session.
- **T10 Settings panel**: groups general, SMTP, STT, TTS voices, parameters
  (06.03 S14, D65); appendix A defaults; "send test email" with the test
  email (06.05); email banner. The operator guide's section on the public URL
  and email: it suggests a no-reply sender address on the operator's own
  domain, set up with the provider's SPF and DKIM records (D159, D167).
  AC: every appendix A parameter can be changed and takes effect without a
  restart.
- **T11 Sign-in**: magic links with "Sign in" button, rate limits,
  `admin-login` (FR-ACC-03…08, 20; D53, D54, D76); the sign-in email
  (06.05, D159). The operator guide's `admin-login` section: run as the
  service user with the service's data directory, e.g. `sudo -u
  speech-shadowing speech-shadowing admin-login --data-dir
  /var/lib/speech-shadowing` (D147, D167).
  AC: a link works once, within 15 minutes, in any browser; loading the link
  page alone doesn't use it.
- **T12 Engine adapters**: OpenAI-compatible STT and TTS clients (ADR 005);
  "Test" buttons with timing (D96); duration logging. The operator guide's
  engines section: how to run them next to a native install, and their
  settings (D167).
  AC: tested against one real STT and one real TTS server.
- **T13 Audio processing**: ffmpeg wrapper: decode, trim, normalise, encode
  MP3, measure duration (ADR 003, D52); an "AI-generated" metadata tag on
  TTS output (D154).
  AC: TTS output and a browser recording both become trimmed, normalised
  MP3s with the right duration; only the TTS file carries the tag.
- **T14 Authoring**: My exercises, editor, segments, TTS queue with status
  polling and one retry, author recording, voices, publish/unpublish, delete,
  regenerate all (FR-AUT, 06.03 S10–S12, D79, D85, D94).
  AC: the admin creates, publishes and unpublishes an exercise with TTS and
  own-recorded segments.

### M2 — Practice (→ testers)

- **T15 Catalogue and exercise page**: home, search, exercise page, Start,
  learner creation (FR-CAT, FR-PRA-00, FR-LRN-01…05); the cookie line under
  Start (D151).
  AC: no cookie is set before Start; a shared exercise link works for a new
  visitor; a test checks that every adjective + animal pair is at most 16
  characters (D146).
- **T16 Scoring**: normalisation with equivalent forms, word alignment, score,
  word diff (FR-SCO-05…10, D35, D36).
  AC: unit tests with a table of reference/transcript pairs and expected
  scores and diffs.
- **T17 Practice loop**: segment view, player with speed, recording limits,
  upload, STT, result, retry/next, summary, preview mode, queue and `503`
  (FR-PRA, FR-SCO-01…04, 11; D73); "Synthetic voice" on TTS audio (D154);
  the README's screenshot (D166).
  AC: the full loop works in Chrome, Firefox and Safari; recordings are gone
  from disk after every attempt, also on errors.
- **T18 Progress and profile**: My progress, deleted/unavailable labels,
  nickname change with checks, uniqueness and the real-name hint (D155),
  forget me (FR-PRG, FR-LRN-06…10,
  D44, D77). Offensive-word lists: if their licence requires credit (e.g.
  CC-BY), add it to `NOTICE` (D105, D140).
  AC: forget me leaves no row of that learner; offensive nicknames in both
  languages are rejected.
- **T19 About, terms and tester checklist**: About page (D86, D91, D97) with
  the two privacy layers (D157) as placeholder text; author terms page
  `/terms` with placeholder text (D156); `docs/tester-checklist` in English
  (D98, D194).
  AC: the owner approves the structure and the checklist; the owner
  replaces the placeholders with the final texts (O3).

### M3 — Authors (→ pilot)

- **T20 Invitations and roles**: accounts page, invite, resend, revoke,
  reinstate, delete, ownership checks on every authoring route
  (FR-ACC-11…14, D20, D55, D122, D128); on an invitation's sign-in page, the
  link to the author terms (FR-ACC-07, D156); the invitation email (06.05,
  D159).
  AC: an author can't see or change another author's drafts, by UI or by
  URL.
- **T21 Cleanup job**: daily deletion of inactive learners, expired links and
  sessions, stray temporary files, unreferenced reference audio (FR-LRN-11;
  the cleanup flow in 05; D113).
  AC: with the parameter set to a short value, the job deletes what it should
  and nothing else.

### M4 — Public

- **T22 Privacy review**: move TLS off Cloudflare and make the client IP
  source match the new edge (D152, D125); apply the outcome of O1, if any.
- **T23 Feedback fixes**: from the testers and pilot stages.
- **T24 Clearer result**: the word diff with what was heard under each
  mistake, the fix cards (06.03 S3, FR-PRA-12, D204); "OK", "Mr", "Mrs",
  "Dr" and "St" equal to their long forms (FR-SCO-06, D205).
  AC: unit tests for the card rules and for the new equal forms; on a phone,
  a long sentence with several mistakes reads without scrolling sideways, in
  both themes.
- **T25 Nightly integration tests**: the tests that need a real external
  program or service (for now, ffmpeg) get the build tag `integration`, in
  `*_integration_test.go` files. They leave CI, which only compiles them, and
  run in a nightly workflow that can also be started by hand (D209).
  AC: no integration test runs on a pull request; without ffmpeg, they fail
  instead of being skipped; a scheduled run on an unchanged `main` stops
  before installing anything, and runs again if the last nightly failed; a
  run started by hand always runs everything.
- **T26 Real-engine test**: one test of the whole practice loop, with the
  real executable, ffmpeg and the engines of `deploy/engines/compose.yaml`:
  setup, an exercise with a generated voice, and that voice sent back as the
  learner's recording. It has the build tag `engines` and its own job in the
  nightly workflow, which also runs on Sundays when `main` hasn't changed
  (D210). The browser side stays out (D98).
  AC: the attempt is stored with a high score, not exactly 100 %, as the
  transcript may vary; no recording is left on disk; the server stops
  cleanly; the job fits GitHub's standard runner, in 20 minutes; its failure
  doesn't hide the results of the other tests.

## Testing (D95)

- **Unit**: normalisation, alignment and scoring (T16) — the most valuable
  tests; nickname checks; permission checks.
- **HTTP**: a few tests with a temporary database: the attempt flow with a
  fake STT, sign-in, ownership. They run with the unit tests, on every pull
  request.
- **Integration**: the tests that need a real external program or service,
  with the build tag `integration`: `go test -tags integration ./...`. They
  run every night (D209).
- **Engines**: the practice loop with the real speech engines, with the build
  tag `engines`: `go test -tags engines ./cmd/speech-shadowing`, with the
  engines of `deploy/engines/compose.yaml` running. It runs every night too
  (D210).
- **Manual**: the tester checklist (D98) before each release.
- No coverage targets.
