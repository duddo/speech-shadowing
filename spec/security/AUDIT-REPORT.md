# Security audit report: Speech Shadowing

| | |
|---|---|
| Date | 15 December 2026 |
| Code | `main` at commit `b53f664`, plus a draft of `THREAT-MODEL.md` |
| Method | Unit review of the `security-audit` skill, with second check, cross-unit, lifecycle, entry-point, variant and chain passes, and a dependency check |
| Reviewers | 47 read-only agent sessions, model `claude-fable-5-2`, high effort |
| Source of truth | The audit's own records (`FINAL-REPORT.md`, `report/findings.json`), kept by the owner |
| Status | As of 18 December 2026: the **Status** lines, section 9 and section 10 |

This document is a readable summary of the audit's final records. It adds no finding and no
verdict to them. Where it groups findings or suggests an order of work, that is the author's
reading and is marked as such. The **Status** lines were added after the audit: they say what
was done about each finding, and where.

## 1. Summary

The audit found **23 findings: none critical, none high, 4 medium and 19 low**. It also found
7 primitives (real weaknesses that need another defect or condition to matter), left 20 facts
for the owner to check, and refuted 2 candidates.

The 23 findings come from 12 root causes. Three of them carry the medium findings:

1. **An uploaded recording is decoded with no limit on its decoded size.** Any learner can do
   this with one request, and it can exhaust the memory of the app or of the host. This is the
   only medium finding that depends on nothing outside the repository.
2. **Form routes accept request bodies of any size**, and with a learner or session cookie the
   temporary files stay until the service restarts. How bad this is depends on the body size
   that the edge lets through.
3. **Session and learner cookies are written on responses that are marked cacheable by
   anyone.** If a cache in front of the app stores and replays those headers, a session token
   reaches other clients. Whether the edge does that is not in the repository.

No finding gives a visitor an account or the admin role directly, and no finding reports a
missing permission check on a route: the entry-point pass compared 9 route groups and
reported nothing new.

**Status, 18 December 2026.** All four medium findings are fixed. Of the 23 findings, 17 are
fixed (pull requests #51, #53, #55, #57 and #59, decisions D187 to D190), 4 wait for the cleanup
job (T21), 1 waits for the edge change (T22), and 1 (finding 5) is kept as designed. Section 9
has the status of each.

## 2. How to read this report

- **Nothing was executed.** Every finding is a claim about the source, with a path through
  the code, made by one model and checked by a second one. Read the cited lines before acting.
- **Severity** follows the skill's scale. Medium is a real boundary violation with limited
  reach or uncommon preconditions. Low is a small effect, or one that needs sustained effort.
- **Conditional** means the missing control is in this repository, but a fact outside it
  decides whether the defect can be used: usually what the Cloudflare edge does. Section 6
  lists those facts.
- **Inferred step** means a reviewer could not read one step of the path, most often Go
  standard library behaviour, and reasoned about it instead.
- **Primitive** means a real weakness that cannot be exploited alone.
- **Numbers** such as "finding 7" are the numbers in `FINAL-REPORT.md`. Section 9 maps them to
  the stable ids (`F-...`, `X-...`).

## 3. Scope and method

The planner divided 70 files into 8 units: the Go code, the templates and scripts, the deploy
files and the workflows. It left out tests, documentation, the spec, fonts, files that are not
code, and the bundled `htmx.min.js`, which is third-party and minified. Each reviewer had only
file read and search tools on the repository. A self-test passed before the first reviewer
started: the agent had no shell, write or network tool, and its read outside the allowed
directories was denied.

| Step | Agents | Result |
|---|---|---|
| Unit review | 8 | 14 findings |
| Second check of those | 2 | 8 confirmed, 4 primitive, 2 refuted |
| Cross-unit pass, round 1 | 2 | 63 open items examined, with 25 stated invariants; 3 new findings; 7 items unresolved |
| Lifecycle pass | 1 + 15 | 15 stored state families; 12 new findings |
| Entry-point pass | 1 + 9 | 9 route groups compared; no new finding |
| Variant search | 3 | 2 new findings |
| Chain step | 1 | 1 chain over 7 primitives |
| Second checks of the passes | 5 | 15 confirmed, 3 primitive |
| Dependency check | none | 10 Go modules sent to OSV, no advisory |

The threat model that guided every reviewer was a draft written just before the audit. Ten of
its statements were assumptions that the owner had not yet corrected, among them three of the
defect classes to look for and all four rules on what a finding must show. The owner confirmed all ten
after the audit, on 18 December 2026; the published threat model no longer marks them.

## 4. Findings by root cause

The grouping is the author's. Where a checker called one finding a duplicate of another, the
text says so.

### A. Uploaded audio is decoded with no bound on output size

**Medium. Finding 1. No outside condition.**

- **Where:** `internal/audio/audio.go:155` (`Recording`); the same holds for `Reference` at
  `audio.go:84`.
- **Who:** any learner, which is any visitor who pressed Start, through
  `POST /exercises/{id}/segments/{n}/attempts` with a file of up to 5 MB.
- **What happens:** ffmpeg writes raw PCM with no `-t` or `-fs` limit, and the trim filter
  reverses the stream twice, which buffers all of it. The app then reads the result whole into
  memory and copies it. The length check comes only afterwards, at `practice.go:128`.
- **Impact:** one request can exhaust the memory of the app or of the host that also runs the
  engines, and fill the data disk while ffmpeg runs. An out-of-memory exit is not caught by
  `recoverPanics`. The service restarts, so the stop is repeatable, not permanent.
- **Not verified:** how far a small, highly compressible input expands within the 60 second
  timeout. The checker found gigabytes plausible but did not read ffmpeg.
- **Fix:** add an output duration cap to both ffmpeg calls (`-t` at the longest allowed
  recording plus slack, `-fs` as a second bound), and check the file size before reading it.
- **Status: fixed** in #51 (D187). Every decode stops at the input's max length plus 1 s,
  counted in samples, with `-t`, `-fs` and a size check before reading as further bounds; input
  past it is refused.

### B. Form routes parse request bodies with no size limit

**Medium (findings 2 and 4) and low (finding 21). Conditional.**

- **Where:** `lang.go:73`, `theme.go:26`, `signin.go:45`; the same parse is in the authoring
  handlers and `engines.go:80` for signed-in accounts. Only the three upload routes limit the
  body (`readUpload`, `engines.go:126`). The server sets no read timeout (`server.go:79-83`).
- **Who:** a learner with a client that is not a browser, which sets
  `Sec-Fetch-Site: same-origin` itself. For finding 21, any visitor.
- **What happens:** `PostFormValue` parses a multipart body of any size. File parts above
  32 MiB go to temporary files in the system temp directory. With a learner or session cookie
  the middleware has replaced the request with a copy, so the files are not removed when the
  request ends.
- **Impact:** one request, or a few, fills the temp filesystem until the service restarts.
  SQLite writes and ffmpeg temp files then fail, and the app stops for everyone. Without a
  cookie (finding 21) the effect lasts only while the connections stay open.
- **Depends on:** the largest body the edge forwards.
- **Not verified:** the spill to temp files and the missed cleanup on a copied request are Go
  standard library behaviour that the reviewers could not read. If Go 1.27 cleans up through
  the copy, the files do not persist.
- **Fix:** one middleware in `routes()` that wraps the body in `http.MaxBytesReader` for every
  request that is not GET or HEAD (small for forms, the upload limit for upload routes), a
  call to `MultipartForm.RemoveAll()` after the handler, and a read timeout on the server.
- **Status: fixed** in #53 (D188). Form routes take at most 1 MB, URL-encoded only, so they
  never parse a multipart body; upload routes keep their limit and remove a parsed form's
  files; the server has a 60 s read timeout. A test reproduced the leftover temporary file
  before the fix.

### C. Cookies are set or cleared on cacheable responses

**Medium (finding 3) and low (findings 16 and 20). Conditional.**

- **Where:** `session.go:63-73`, `learner.go:66-74`, the static file route at `server.go:214`,
  and the cache header of `/audio` at `author.go:456-458`.
- **What happens:** `loadSession` and `loadLearner` wrap every route. They renew the cookie,
  which sends the token again, or clear it, also on `/audio/{file}` (sent as
  `public, max-age=31536000, immutable`) and on `/static/` (no `Cache-Control`, no `Vary`).
- **Impact, if a shared cache stores and replays `Set-Cookie`:** a later client that fetches
  the same file receives the session token of an author or the admin, or a learner's token.
  One request with a made-up cookie can also plant a cookie-clearing response that signs out
  every account, or deletes every learner's cookie and with it their progress.
- **Depends on:** a cache in front of the app that stores responses carrying `Set-Cookie`.
  The checker of finding 20 notes this is not known default behaviour for common caches.
- **Fix:** write no cookie on `/audio/` and `/static/`, and send `Cache-Control: private` or
  `no-store` on any response where the middleware does write one.
- **Status: fixed** in #55. Every cookie is written with `Cache-Control: no-store`, and
  `/static/` and `/audio/` never write one.

### D. An account's sessions cannot be ended from the app

**Low. Findings 5 and 6. High confidence.**

- **Where:** `internal/accounts/accounts.go:127-148` (`SessionAccount`),
  `internal/accounts/links.go:146` (`UseLink`).
- **What happens:** sign-out deletes only the session of the current cookie. A new sign-in,
  and the admin recovery link, add a session and end only the one this browser had. A session
  is renewed on use with no maximum age. When the admin lowers the session lifetime, a session
  that the new value would count as expired is still accepted on its old expiry and then gets
  a full new term.
- **Impact:** whoever holds a copied or forgotten session cookie keeps the account for as long
  as they use it, and the owner cannot evict them except by deleting rows in the SQLite file.
  The checker notes this matters only after a session is already compromised, and that
  per-session sign-out and renewal are the documented design (FR-ACC-09, FR-ACC-10).
- **Fix:** delete the account's other sessions in `UseLink` on recovery, or on every sign-in;
  add an action that ends all sessions; refuse sessions older than a fixed maximum; shorten
  stored expiries when the lifetime is lowered.
- **Status: fixed in part** in #59 (D190): a recovery link ends every session of the admin.
  The rest is kept as designed (FR-ACC-09, FR-ACC-10, D141): sessions renewed on use, no
  maximum age, no "sign out everywhere".

### E. Reference audio files are never deleted

**Low. Findings 7 and 8 (8 is a duplicate of 7). Already planned as T21.**

- **Where:** `internal/exercises/exercises.go` (delete, replace and unpublish change rows
  only), `author.go:439-458` (`audioFile`).
- **What happens:** no flow removes an audio file when its segment stops naming it, and
  `/audio/{file}` serves any existing file with a well-formed name, without checking that a
  published segment still refers to it.
- **Impact:** an author's own voice recording stays downloadable at its URL after the author
  deleted, replaced or unpublished it, so "deleted with the segment" in NFR-PRIV-01 is not
  kept. The audio folder also grows without bound.
- **Fix:** the cleanup job of D113 and T21, with a grace period for saves in flight, or
  removal of the old file once the row change commits.
- **Status: open**, assigned to the cleanup job (T21).

### F. Learner tokens never expire and the inactivity setting does nothing

**Low. Findings 9 and 10 (10 is a duplicate of 9). Already planned as T21 and T18.**

- **Where:** `internal/learners/learners.go:68-83` (`ByToken`),
  `internal/settings/params.go:203-205`.
- **What happens:** the admin panel offers "Delete learners inactive for N months", but the
  setting has no reader. `ByToken` has no time condition, no code deletes learners, attempts,
  or expired sessions and links, and there is no "forget me" route yet.
- **Impact:** an old learner cookie works for ever and nobody can revoke it. Nicknames, token
  hashes and attempts of learners, who can be minors, stay past the retention limit of
  NFR-PRIV-01. The data reached is one learner's nickname and scores.
- **Fix:** the cleanup job; until it exists, an inactivity condition in `ByToken`; and
  `POST /me/forget`.
- **Status: open**, assigned to the cleanup job (T21); "forget me" comes with T18.

### G. The per-IP sign-in limit does not count clients correctly

**Low. Findings 11 and 18. Conditional.**

- **Where:** `internal/server/ratelimit.go:66-75` (`clientIP`), `signin.go:53`.
- **Finding 11:** behind a proxy other than Cloudflare that removes `CF-Connecting-IP`, as the
  operator guide instructs, every visitor shares the proxy's address. Five requests an hour
  from one visitor then block sign-in link requests for all accounts.
- **Finding 18:** the key is the full address, so an IPv6 client with a /64 gets a new counter
  for each request and only the per-email limit remains. This holds if the edge passes the
  full IPv6 address.
- **Fix:** skip the per-IP key when no client address header is present and the peer is
  loopback, or add a setting for the trusted header; key IPv6 addresses on their /64 prefix.
- **Status: fixed in part** in #59 (D190): IPv6 addresses count by their /64 (finding 18).
  Finding 11 is open, assigned to T22, where the edge and the client IP source change.

### H. The sign-in reply takes longer when the email has an account

**Low. Findings 12 and 22 (the same defect, reported at two places).**

- **Where:** `internal/server/signin.go:60`, `internal/accounts/links.go:40-87`.
- **What happens:** the link is created before the reply. With no account that is one SELECT;
  with an account it is a DELETE, an INSERT and a commit, then the email is rendered. Only the
  SMTP send was moved after the reply (D172).
- **Impact:** response time can tell which emails have an account, which FR-ACC-03 excludes.
  Whether the difference is measurable through the edge was not verified, and the rate limit
  slows the measurement.
- **Fix:** create the link in the background task together with the send.
- **Status: fixed** in #59 (D190), another way: the reply takes at least 300 ms, whether or not
  the email has an account.

### I. Log redaction misses part of an email with an apostrophe

**Low. Finding 13.**

- **Where:** `internal/email/email.go:159` (`Redact`).
- **What happens:** the pattern excludes `'`, so `o'brien@example.org` is logged as
  `o'<email>`: the start of the local part leaks. The checker found the second half of the
  original claim, about quoted local parts, to be wrong.
- **Fix:** let the local part match `'`, or replace the known recipient literally first.
- **Status: fixed** in #59 (D190): the local part may contain `'`.

### J. The origin check ignores the scheme, and no HSTS header is sent

**Low. Finding 17 and the chain in finding 14. Conditional.**

- **Where:** `internal/server/middleware.go:57-63` (`sameOrigin`), `middleware.go:31-40`,
  `internal/engine/engine.go:62`.
- **Finding 17:** `sameOrigin` compares only the host of `Origin` with `Host`, never the
  scheme, and it uses that fallback even when `Sec-Fetch-Site` is present and says the request
  is not same-origin. An attacker on the network path of a signed-in admin or author can then
  post a form from `http://<host>` to the https site as that account, for example to point
  the STT endpoint or the SMTP host at their own server.
- **Finding 14:** with that forged settings post, the attacker's STT host can answer with a
  redirect, because the engine client follows redirects. The app then requests internal URLs
  and returns a non-JSON reply as the transcript of the attacker's own attempt.
- **Depends on:** a victim browser that holds no HSTS policy for the host and sends
  `SameSite=Lax` cookies across schemes.
- **Fix:** accept only `same-origin` when `Sec-Fetch-Site` is present; use the `Origin`
  fallback only when it is absent, and compare the scheme; send `Strict-Transport-Security`;
  set `CheckRedirect` to `http.ErrUseLastResponse` in `engine.New`.
- **Status: fixed** in #57 (D189), as suggested. A test reproduced the followed redirect before
  the fix.

### K. Raw TTS errors are shown to authors

**Low. Findings 15 and 23 (23 is a duplicate of 15).**

- **Where:** `internal/exercises/queue.go:223-224`, `internal/web/templates/exercise.html:151`.
- **What happens:** a failed TTS job stores the raw error, which the editor prints to the
  exercise's author: the engine's host and port, up to 200 characters of the engine's error
  body, and local paths. No API key is included. A code comment records showing the error to
  the author as intended, but not this level of detail.
- **Fix:** show authors a fixed message and keep the detail for the admin or the log.
- **Status: fixed** in #59 (D190): only the admin sees the detail; it is also in the log.

### L. Pages for signed-in accounts carry no Cache-Control

**Low. Finding 19. Conditional.**

- **Where:** `internal/server/server.go:388-394` (`execute`).
- **What happens:** HTML pages are sent with `Vary: Cookie` but no `Cache-Control`. Only the
  two `/auth/{token}` handlers set `no-store`.
- **Impact:** on a shared computer, the next person can see an author's drafts or the admin's
  list with account emails in the browser's stored pages after sign-out. No secret is in
  those pages. The edge case needs a cache that stores HTML and ignores `Vary: Cookie`.
- **Fix:** `Cache-Control: no-store` when the request has an account, and `private` or
  `no-store` when it has a learner.
- **Status: fixed** in #55: pages are `no-store` for an account and `private, no-cache` for
  anyone else.

## 5. Primitives

Each is a real weakness that an attacker cannot use alone.

| Id | Weakness | Where | It would need | Status |
|---|---|---|---|---|
| X-eb81bac9d5 | A deleted exercise's id is reused, so an in-flight authoring request of the old author acts on another author's new exercise | `internal/exercises/exercises.go:430` | An author account, which the code cannot create yet | Open, assigned to T20 |
| X-319a4e84d5 | An author's recording upload outlives its exercise and lands on another author's draft segment | `internal/exercises/exercises.go:404` | An author account, plus precise timing | Open, assigned to T20 |
| F-6beeb35eec | The engine HTTP client follows redirects | `internal/engine/engine.go:62` | Control of an engine's reply. Finding 14 supplies that | Fixed in #57 (D189) |
| F-ebe4d1be2c | ffmpeg probes every input format on uploaded bytes, with no format or protocol restriction | `internal/audio/audio.go:84` | An ffmpeg defect or loosened defaults | Fixed in #51 (D187): formats and protocols restricted |
| F-3507d8f7ff | Scoring has no cap on transcript size: quadratic CPU and a large cost matrix | `internal/scoring/scoring.go:77` | A faulty or compromised STT engine | Fixed in #59 (D190): at most 1000 words |
| F-3cc492d056 | The release job with write tokens runs third-party actions referenced by mutable tags | `.github/workflows/release.yml:48` | Compromise of one of those actions | Fixed in #59 (D190): actions pinned to commit ids |
| X-9cb605486c | The release workflow gives write tokens to any tagged commit, with no check that it is on `main` | `.github/workflows/release.yml:8` | A maintainer tagging an unreviewed fork commit | Fixed in #59 (D190), and a tag ruleset on GitHub |

The first two become reachable when the invitation flow (T20) lets author accounts exist.
The chain of finding 14 needed both finding 17 and F-6beeb35eec; both are fixed.

## 6. Facts for the owner to check

The reviewers could not read these. Each decides one or more items above.

**Status, 18 December 2026.** The fixes made most of these facts irrelevant: the body limits
(#53) settle the first, the cookie rules (#55) the second and third, HSTS from the app (#57) the
fourth, and the /64 key (#59) the fifth; the sixth waits for T22. The edge was set up by the
owner following a checklist (HSTS, caching that respects the app's headers, no Pseudo IPv4, a
rate-limit rule on sign-in). The ffmpeg questions are settled by the format whitelist and the
log tail (D187). `TestConnectionSettings` checks the SQLite connection keys. A tag ruleset lets
only the owner push `v*` tags, and the release checks that the tagged commit is on a branch of
the repository (D190).

**The edge (Cloudflare, or another proxy)**

- The largest request body it forwards. Decides findings 2, 4 and 21.
- Whether it stores responses that carry `Set-Cookie` and replays the header. Decides
  findings 3, 16 and 20.
- Whether it caches HTML and ignores the `Cookie` header. Decides finding 19.
- Whether it sends an HSTS policy for the host. Decides findings 17 and 14.
- Whether the site is reachable over IPv6, with the full address in `CF-Connecting-IP`.
  Decides finding 18.
- Whether the app is ever deployed behind another proxy. Decides finding 11.

**ffmpeg on the host**

- Whether it detects playlist formats (HLS, concat) by content for a file with no extension,
  and whether its defaults block every resource such an input names. Decides primitive
  F-ebe4d1be2c.
- How much it writes to stderr at `-v error` for a corrupt stream. The app collects stderr in
  an unbounded buffer (`audio.go:278`), so a large ratio would be a variant of finding 1.

**Dependencies and engines**

- Whether `modernc.org/sqlite` v1.62.0 applies the `_foreign_keys`, `_journal_mode` and
  `_busy_timeout` keys of the connection string (`internal/database/database.go:31`). The
  reviewers point to `TestConnectionSettings` in `internal/database/database_test.go` as the
  check. If the driver ignored them, foreign keys would not be enforced.
- The longest transcript the STT engine can return for a recording within the length limit.
  Decides primitive F-3507d8f7ff.

**GitHub settings**

- Who can push `v*` tags and on which commits (rulesets, environments), and whether test-build
  tags are ever pushed on commits from fork pull requests. Decides primitive X-9cb605486c.

**One open candidate, not checked**

- `POST /sign-in` sent with a valid cookie may leave temp files behind in the same way as
  `/lang` and `/theme`. The fix of group B covers it.

## 7. Refuted

| Id | Claim | Why it was refuted |
|---|---|---|
| F-5c36c5853f | An anonymous sign-in request deletes the account's pending invitation or recovery link | It is the documented rule (FR-ACC-04, D129, operator guide), and no code creates invitations yet |
| F-281a64d72f | The per-email sign-in limit lets any visitor lock an account owner out | The limit is the documented control (FR-ACC-05), and the threat model does not count this as a denial of service |

The checker is a model too: read the reason before closing either one.

## 8. What the audit did not cover

- **Execution.** No code ran, so no finding is reproduced.
- **The Go standard library.** It was not checked against OSV, because `go.mod` gives a
  minimum version and not the toolchain of the build. Several inferred steps also rest on
  standard library behaviour that the reviewers could not read.
- **Round 2 of the cross-unit pass.** Not run: no dependency source was worth fetching. Its
  7 unresolved items are in section 6.
- **History lens and dependency parsers.** Nothing to run them on: no commit names a security
  fix, and no dependency parses untrusted formats.
- **A second unit pass.** One reviewer read each unit once. A second pass finds part of what
  the first misses.
- **Code that does not exist yet.** `/admin/accounts`, `/me`, `/progress`, the cleanup job
  and the invitation flow were not reviewed.
- **The deployed system.** Edge settings, the host's ffmpeg and the GitHub repository settings
  are outside the repository.

## 9. Finding index

| # | Id | Severity | Conditional | Location | Found by | Group | Status |
|---|---|---|---|---|---|---|---|
| 1 | F-04bd328a60 | medium | no | `internal/audio/audio.go:155` | unit review | A | Fixed #51 |
| 2 | F-e3d4aa1be6 | medium | yes | `internal/server/server.go:253` | unit review | B | Fixed #53 |
| 3 | X-e5307f7269 | medium | yes | `internal/server/session.go:72` | lifecycle pass | C | Fixed #55 |
| 4 | X-29f76dd2a5 | medium | yes | `internal/server/theme.go:26` | variant search | B | Fixed #53 |
| 5 | X-38b7e190a9 | low | no | `internal/accounts/accounts.go:130` | lifecycle pass | D | Kept as designed |
| 6 | X-35c5d8055f | low | no | `internal/accounts/links.go:146` | lifecycle pass | D | Fixed #59 (recovery) |
| 7 | X-681df2a691 | low | no | `internal/exercises/exercises.go:194` | lifecycle pass | E | Open, T21 |
| 8 | X-e5552ddacf | low | no | `internal/exercises/exercises.go:318` | lifecycle pass | E | Open, T21 |
| 9 | X-d6112c4925 | low | no | `internal/learners/learners.go:70` | lifecycle pass | F | Open, T21 |
| 10 | X-1bb66054c2 | low | no | `internal/learners/learners.go:70` | lifecycle pass | F | Open, T21 |
| 11 | X-e9f1ad9f0e | low | yes | `internal/server/ratelimit.go:70` | cross-unit pass | G | Open, T22 |
| 12 | F-2b243d6bf7 | low | no | `internal/accounts/links.go:42` | unit review | H | Fixed #59 |
| 13 | F-aa7fbbb49a | low | no | `internal/email/email.go:159` | unit review | I | Fixed #59 |
| 14 | X-09e7577c96 | low | yes | `internal/engine/engine.go:62` | chain step | J | Fixed #57 |
| 15 | F-ab7a1b5d65 | low | no | `internal/exercises/queue.go:224` | unit review | K | Fixed #59 |
| 16 | X-61361e06c6 | low | yes | `internal/server/learner.go:73` | lifecycle pass | C | Fixed #55 |
| 17 | X-a0191faccd | low | yes | `internal/server/middleware.go:62` | lifecycle pass | J | Fixed #57 |
| 18 | X-26267e6c66 | low | yes | `internal/server/ratelimit.go:67` | lifecycle pass | G | Fixed #59 |
| 19 | X-cc7953f5e1 | low | yes | `internal/server/server.go:393` | cross-unit pass | L | Fixed #55 |
| 20 | X-d73d89b7f2 | low | yes | `internal/server/server.go:214` | variant search | C | Fixed #55 |
| 21 | F-0480e20387 | low | yes | `internal/server/signin.go:45` | unit review | B | Fixed #53 |
| 22 | F-f882dd1aee | low | no | `internal/server/signin.go:60` | unit review | H | Fixed #59 |
| 23 | F-5fd3cd134b | low | no | `internal/web/templates/exercise.html:151` | unit review | K | Fixed #59 |

The second check confirmed all 23. Findings 2, 20 and 21 were reported one level higher by
their reviewer and lowered by the checker.

## 10. What was done, and what is open

The audit suggested an order of work; this is what came of it, by 18 December 2026.

| Pull request | Groups | Decision |
|---|---|---|
| #51 Bound the size of decoded audio | A; primitive F-ebe4d1be2c; the ffmpeg log of section 6 | D187 |
| #53 Limit request bodies | B | D188 |
| #55 Cache headers for responses with cookies | C, L | — |
| #57 Tighten the origin check, add HSTS, stop engine redirects | J; primitive F-6beeb35eec | D189 |
| #59 Security hardening | D (recovery), G (IPv6), H, I, K; primitives F-3507d8f7ff, F-3cc492d056, X-9cb605486c | D190 |

**Still open:**

- **T21, the cleanup job:** groups E and F (findings 7 to 10). "Forget me", also part of F's
  fix, comes with T18.
- **T20, invitations:** the two id-reuse primitives, X-eb81bac9d5 and X-319a4e84d5, which become
  reachable when author accounts exist.
- **T22, privacy review:** finding 11, the client IP behind a proxy other than Cloudflare.
- **Kept as designed:** finding 5, sessions renewed on use with no maximum age and no "sign out
  everywhere" (FR-ACC-09, FR-ACC-10, D141).

**Next audit:** a full audit before the public stage (M4), with a fresh threat model. It also
covers the code this audit could not see (section 8).

## 11. Files of the audit

The owner keeps the audit's own files, outside the repository:

- `FINAL-REPORT.md`: the full record of every finding, with the path, the missing control and
  the checker's reasoning.
- `report/findings.json` and `final.json`: the same in machine-readable form.
- `report/audit.sarif`: the unit review findings in SARIF.
- `report/baseline.json`: the baseline for an incremental audit or the review of one change.
