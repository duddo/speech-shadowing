# Threat model: Speech Shadowing
<!-- threat-model-format: 1 -->

## System
A web app to practise English pronunciation: one Go executable (`net/http`, `html/template`,
htmx), SQLite and audio files in a data directory, ffmpeg for all audio processing. It runs as a
systemd service or a container on the operator's server: one instance, one site, one admin, tens
of learners, who can be minors (D3, D13). It is reached from the internet only through an edge
that ends TLS (Cloudflare Tunnel in the pilot, D61, D152); the app speaks plain HTTP on
`127.0.0.1:8080` and its port must not be exposed (D125). Speech engines (STT, TTS) are separate
servers that the operator controls, reached by the URLs in the settings (D63, D153); email goes
through an SMTP provider. Does not ship: `*_test.go`, `spec/`, `docs/`. Not in the code yet:
`/progress`, `/me`, `/about`, `/terms` and `/admin/accounts` of spec 06.02.

## Principals
- P1 Visitor: anyone on the internet, no cookie. Controls: path, query, headers and body of every
  request, also `CF-Connecting-IP` if the port is reached without the edge. Trusted for: nothing.
- P2 Learner: a browser with a `learner` cookie. Any visitor becomes one by pressing Start, with
  no sign-up (ADR 008). Controls: the recording it uploads (multipart `audio`, any bytes up to the
  upload limit), path ids. Trusted for: its own attempts and progress.
- P3 Contributor: anyone who opens a pull request from a fork. Controls: the code and workflow
  files that CI runs. Trusted for: nothing.
- P4 Author: an account invited by the admin, signed in with an emailed link. Controls: title,
  description, voice and segment text of its exercises, the recording it uploads as reference
  audio. Trusted for: its own exercises, shown to every visitor once published; nothing else (D20).
- P5 External services: the speech engines, the SMTP server, the edge. Control: their replies
  (transcript text, audio bytes, SMTP replies) and the headers the edge adds. Trusted for: honest
  replies (assumed); the engines run on servers the operator controls (D153).
- P6 Admin: the one admin account, created at the setup URL. Controls: every setting (public URL,
  SMTP host and credentials, engine endpoints and API keys, parameters) and every exercise. Trusted
  for: everything in the app, also where it connects to (05). In v1 the admin is the operator (assumed).
- P7 Operator: has a shell on the server: reads the log (setup URL), runs `admin-login`, chooses
  flags, edge and engines. Maintainers who push tags publish releases. Trusted for: everything (D76).

## Assets
- A1 Account sessions and sign-in links: whoever holds one acts as that author or as the admin.
- A2 The admin role: all settings, with the SMTP password and the engine API keys (NFR-SEC-08).
- A3 Learner recordings and transcripts: voices of minors, never stored, never sent to a third
  party (D3, D15, D153).
- A4 Learner identity and progress: the learner token, nickname and attempts.
- A5 Exercises: an author's drafts, hidden until published, and the integrity of published text
  and audio, which every visitor gets.
- A6 Account emails: which emails have an account (FR-ACC-03); no personal data in logs (D93).
- A7 The server: files outside the data directory, the ability to run commands, and the services
  reachable only from it (engines on `127.0.0.1`, the local network).
- A8 Scoring for everyone: two transcriptions at once (D73), one disk, one process.
- A9 Release files: the executables, the image and `install.sh`, which operators run as root.

## Wanted
- W1 A visitor or learner gets an author's or the admin's session without that account's link: a
  guessable or reusable token, a used, expired or revoked link or session that still works, a
  setup URL that works after setup. Where: S2. Why: the admin holds every secret (assumed).
- W2 An author reads or changes another author's exercise or draft, a visitor sees a draft, or a
  non-admin reaches an admin action. Where: S1, S3, S4. Why: NFR-SEC-06, D20.
- W3 An uploaded file makes the server read a file outside `tmp/`, fetch a URL, write outside
  the data directory or run a command, through ffmpeg or the upload path, and the result reaches
  the uploader, for example as published reference audio. Where: S1, S3, S4. Why: uploads are
  the only complex input a learner controls (assumed).
- W4 A privacy promise is broken: a learner recording or transcript is stored, logged, left
  behind after an error, or sent anywhere but the configured STT engine; a log line holds an IP
  address, nickname, email or token; a reply, its status or its timing tells whether an email has
  an account. Where: S1, S2, S5. Why: D3, D15, D93, D147, D172, FR-ACC-03.
- W5 Text that an author, a learner or an engine controls (title, description, segment text,
  nickname, transcript words, an engine's error reply) runs as script or markup in another user's
  browser, or gets past the content security policy. Where: S1, S3, S4, S5. Why: NFR-SEC-04, 05.
- W6 A request that changes state is accepted from another site, or a redirect leaves the site.
  Where: S5. Why: NFR-SEC-03, D83.
- W7 One request, or a small fixed number, from a visitor or learner stops the app for everyone
  for good: a transcription slot never freed, a temporary file never deleted, a read with no
  size limit, a panic that ends the process. Where: S1, S5. Why: one instance for all (assumed).
- W8 A pull request from a fork gets a write token or a secret, or the release or the installer
  accepts a file that is not the one built from the tagged commit. Where: S6. Why: operators run
  the result as root (assumed).

## Not wanted
- N1 Getting around the per-IP sign-in limit with a forged `CF-Connecting-IP`, when the app's
  port is reached without the edge. Reason: accepted risk, the operator must not expose the port.
  Source: D125, operator guide "Don't expose the app's port".
- N2 A client that creates many learners or sends many attempts, and scoring that is slow or
  "busy" while the transcription slots are taken. Reason: accepted for tens of users, the queue
  bounds CPU use. Source: D134, D73, 05 "Known limits".
- N3 The SMTP password and the engine API keys kept readable in the database, and anything that
  needs read access to the data directory. Reason: they must be sent to the provider; the
  directory is readable only by the app's user. Source: NFR-SEC-08, D119.
- N4 No CSRF tokens. Reason: `SameSite=Lax` cookies and the `Origin` / `Sec-Fetch-Site` check are
  the chosen defence. Source: D83, D124, D148.
- N5 A sign-in token in the URL, and a link that works in a browser other than the one that asked
  for it. Reason: by design. Source: ADR 006, FR-ACC-06, D148.
- N6 Anything that needs a shell as the service user or root: reading the setup URL in the log,
  running `admin-login`, reading the database. Reason: the operator is trusted. Source: D57, D76.
- N7 The edge seeing decrypted traffic, and the app speaking plain HTTP behind it. Reason:
  accepted until the public stage. Source: D69, D152, NFR-SEC-01.
- N8 Rate-limit counters that reset on restart. Reason: single instance, less data. Source: D80.

## Validation
- V1 A finding names the request (method, path, fields), the principal that sends it, and the
  path in the code from the handler to the operation that does the harm (assumed).
- V2 A permission finding names the route and the check that is missing or wrong on it:
  `requireAccount`, `requireAdmin`, `ownExercise`, `ownSegment` or `visibleExercise` (assumed).
- V3 A denial of service counts only if a visitor or learner causes it with one request or a
  small fixed number, and N2 does not cover it (assumed).
- V4 A finding that depends on the edge, the proxy or the operator's set-up says so as a
  condition. It does not guess what Cloudflare adds or removes (assumed).
- V5 The project's tests are `go test ./...`; the permission tests are in `internal/server/`
  (`auth_test.go`, `author_test.go`, NFR-MNT-02). The audio tests need ffmpeg.

## Surfaces
### S1 Public pages and practice
- paths: `internal/server/catalogue.go`, `internal/server/practice.go`,
  `internal/server/learner.go`, `internal/server/slots.go`, `internal/server/lang.go`,
  `internal/server/theme.go`, `internal/learners/**`, `internal/progress/**`,
  `internal/scoring/**`, `internal/fold/**`, `internal/audio/**`
- reached by: P1, P2; P4 and P6 for the preview of a draft
- input: path ids `{id}` and `{n}`, the query `q`, the `learner` cookie, the multipart `audio`
  upload, the fields `lang`, `theme` and `return`, `Accept-Language`
- invariants:
  - I1 A draft's pages, start, attempts and summary answer 404 to everyone but its author and
    the admin. Enforced: `internal/server/catalogue.go` `visibleExercise`.
  - I2 An attempt needs a `learner` cookie whose token hash is in the database. Enforced:
    `internal/server/practice.go` `practiceSegment`, `internal/server/learner.go` `loadLearner`.
  - I3 An upload's body is limited before it is parsed, and a larger file is refused. Enforced:
    `internal/server/engines.go` `readUpload`.
  - I4 A learner recording exists only in memory and in files with random names in `tmp/`, which
    are deleted before the call returns, also on errors. Enforced: `internal/audio/audio.go`
    `Recording`, `tempFile`.
  - I5 A transcription slot is freed when the transcription ends, also on a panic. Enforced:
    `internal/server/practice.go` `attempt`, `internal/server/slots.go` `acquire`.
  - I6 The `return` field redirects only to a path on this site. Enforced:
    `internal/server/lang.go` `localPath`.
- sinks: the ffmpeg process, the request to the STT engine, rows in `attempts`, files in `tmp/`

### S2 Sign-in, sessions and setup
- paths: `internal/server/signin.go`, `internal/server/session.go`, `internal/server/setup.go`,
  `internal/server/ratelimit.go`, `internal/server/recovery.go`, `internal/accounts/**`,
  `internal/email/**`, `cmd/speech-shadowing/**`
- reached by: P1, P4, P6; P7 through `admin-login`
- input: the `email` field, `{token}` and `{secret}` in the path, the `session` cookie, the
  `CF-Connecting-IP` header
- invariants:
  - I1 A link works once, before it expires, for an account that is invited or active; marking
    it used is one statement. Loading its page with GET does not use it. Enforced:
    `internal/accounts/links.go` `UseLink`, `CheckLink`.
  - I2 A new link deletes the account's older unused links. Enforced:
    `internal/accounts/links.go` `newLink`.
  - I3 A session is accepted only before its expiry and while its account is active. Enforced:
    `internal/accounts/accounts.go` `SessionAccount`.
  - I4 Sign-out deletes the session on the server, and signing in with a link ends the session
    the browser had. Enforced: `internal/server/session.go` `signOut`,
    `internal/server/signin.go` `useLink`.
  - I5 `POST /sign-in` gives the same reply whether or not the email has an account, and sends
    the email after the reply. Enforced: `internal/server/signin.go` `requestLink`,
    `sendInBackground`.
  - I6 Sign-in requests are limited per IP address and per email, per hour. Enforced:
    `internal/server/signin.go` `requestLink`, `internal/server/ratelimit.go` `allow`.
  - I7 The setup URL works only while no admin exists, with the secret of this start, compared
    in constant time; a second admin can't be created. Enforced: `internal/server/setup.go`
    `validSetupSecret`, `internal/accounts/accounts.go` `CreateAdmin`.
- sinks: rows in `account_sessions` and `sign_in_links`, the `session` cookie, the admin
  account, emails sent through the SMTP server

### S3 Authoring
- paths: `internal/server/author.go`, `internal/exercises/**`, `internal/audio/**`
- reached by: P4, P6
- input: `{id}` and `{sid}` in the path, the fields title, description, voice, text and `dir`,
  the multipart `audio` upload (the author's recording), the `{file}` of `/audio/{file}`
- invariants:
  - I1 Every `/author` route needs a signed-in account. Enforced: `internal/server/server.go`
    `routes`, `internal/server/session.go` `requireAccount`.
  - I2 Every authoring handler loads the path's exercise through `ownExercise` or `ownSegment`:
    the account's own, or any for the admin; otherwise 404. Enforced:
    `internal/server/author.go` `ownExercise`, `ownSegment`, `changeSegment`.
  - I3 A segment is looked up by its exercise's id and its own id together. Enforced:
    `internal/exercises/exercises.go` `GetSegment`, `changeSegment`.
  - I4 Only a draft can be changed. Enforced: `internal/exercises/exercises.go` `draftVoice`.
  - I5 `/audio/{file}` serves only names of the form the app creates (32 hex digits and `.mp3`)
    from the audio folder. Enforced: `internal/server/author.go` `audioName`, `audioFile`.
- sinks: rows in `exercises` and `segments`, the ffmpeg process, files in `audio/` served to
  every visitor, text sent to the TTS engine

### S4 Admin settings and engine tests
- paths: `internal/server/settings.go`, `internal/server/engines.go`, `internal/settings/**`,
  `internal/engine/**`
- reached by: P6; P5 through its replies
- input: the settings fields (public URL, SMTP host, port, user, password and sender, engine
  endpoints, models, voice ids and API keys, parameters), the multipart `audio` of the STT test,
  `voice` and `text` of the TTS test, the engines' replies
- invariants:
  - I1 Every `/admin` route is wrapped in `requireAdmin`. Enforced: `internal/server/server.go`
    `routes`, `internal/server/session.go` `requireAdmin`.
  - I2 A URL in the settings is `http` or `https` with a host, and no user, query or fragment.
    Enforced: `internal/server/settings.go` `parseURL`.
  - I3 An engine's reply is read up to a size limit, within the external timeout. Enforced:
    `internal/engine/engine.go` `post`.
- sinks: HTTP requests to the configured endpoints with the API key, the SMTP connection with
  the password, the settings rows, the `data:` URL of the TTS test (`template.URL`)

### S5 Every request: middleware, templates, static files
- paths: `internal/server/server.go`, `internal/server/middleware.go`,
  `internal/server/datadir.go`, `internal/web/**`, `internal/i18n/**`, `internal/database/**`,
  `internal/migrations/**`
- reached by: P1, P2, P4, P6
- input: every header, cookie and path; the values that templates and scripts show
- invariants:
  - I1 A request that is not GET or HEAD is refused unless `Sec-Fetch-Site` is `same-origin` or
    the `Origin` host equals `Host`. Enforced: `internal/server/middleware.go` `checkOrigin`,
    `sameOrigin`.
  - I2 Every response carries the content security policy (scripts and styles only from the
    site), `Referrer-Policy: same-origin`, `X-Content-Type-Options: nosniff` and
    `X-Frame-Options: DENY`. Enforced: `internal/server/middleware.go` `securityHeaders`.
  - I3 Until setup is finished, every route but the setup URL, static files and `/health` shows
    "setup in progress". Enforced: `internal/server/setup.go` `setupGate`.
  - I4 HTML comes only from `html/template`, rendered into a buffer first. Enforced:
    `internal/server/server.go` `parsePages`, `execute`.
  - I5 The data directory and its folders are created with mode 0700. Enforced:
    `internal/server/server.go` `Run`, `internal/server/datadir.go` `prepareDataDir`.
- sinks: HTML output, cookies, log lines

### S6 Release and install
- paths: `.github/workflows/*.yml`, `deploy/**`
- reached by: P3 through pull requests; maintainers through tags; P7 runs the result
- input: the contents of a pull request, the tag name, the files of a release
- invariants:
  - I1 CI on pull requests has a read-only token and no secrets. Enforced:
    `.github/workflows/ci.yml` `permissions`.
  - I2 A release is built only from a pushed `v*` tag, after vet and tests. Enforced:
    `.github/workflows/release.yml`.
  - I3 The installer downloads only over HTTPS from the repository's releases and checks each
    file against the release's `SHA256SUMS`. Enforced: `deploy/install.sh` `fetch`, `download`.
  - I4 The service runs as its own user with umask 0077 and write access only to its data
    directory; the image runs as a non-root user. Enforced: `deploy/speech-shadowing.service`,
    `deploy/Containerfile`.
  - I5 The compose files publish ports on `127.0.0.1` only. Enforced: `deploy/compose.yaml`,
    `deploy/engines/compose.yaml`.
- sinks: the published executables and image, files installed as root, the systemd unit

## Global invariants
- G1 Every secret token (learner, session, sign-in link, setup secret) is 130 random bits from
  `crypto/rand`. Stored tokens are kept only as SHA-256 hashes and found by hash; the setup
  secret stays in memory. Enforced: `internal/accounts/accounts.go` `NewSession`, `hash`,
  `internal/learners/learners.go` `Create`, `hash`, `internal/server/setup.go` `newSetupSecret`.
- G2 Every cookie is `Secure`, `HttpOnly` and `SameSite=Lax`. Enforced:
  `internal/server/session.go` `setSessionCookie`, `internal/server/learner.go`
  `setLearnerCookie`, `internal/server/lang.go` `setLang`, `internal/server/theme.go` `setTheme`.
- G3 Logs hold no IP address, nickname, email or token: request lines are method, path, status
  and duration, with the secret part of `/auth/` and `/setup/` paths hidden. Enforced:
  `internal/server/middleware.go` `logRequests`, `redactPath`, `recoverPanics`,
  `internal/email/email.go` `Redact`.
- G4 Every call to ffmpeg, an engine or the SMTP server has the external timeout (D118).
  Enforced: `internal/audio/audio.go` `run`, `internal/engine/engine.go` `post`,
  `internal/email/email.go` `Send`.
