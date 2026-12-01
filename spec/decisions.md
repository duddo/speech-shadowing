# Decisions and open issues

The decision log records every choice made while writing the spec. Choices
with real alternatives have a full write-up in `adr/`, linked from the row.

## Decision log

| #  | Date | Decision | Rationale |
|----|------|----------|-----------|
| D1 | 2026-11-28 | Final target is the general public, with a staged rollout: friends (testers), then one English teacher, then everyone. Main persona: young Italian students of scuola secondaria di primo grado (ages ~11–14), not exclusively. | Real-world use and feedback before opening up; the owner knows this audience. |
| D2 | 2026-11-28 | English is the only target language. Language must not be hard-coded, so others can be added later. | Owner can evaluate English pronunciation only; keep expansion possible. |
| D3 | 2026-11-29 | Learner recordings are never stored: they are deleted right after scoring. Only the score is kept, tied to the learner (transcripts: see D15). | Simplicity and privacy, since learners can be minors. |
| D4 | 2026-11-29 | The UI is bilingual, Italian and English, with a button to switch. | Main persona is Italian; English for everyone else. |
| D5 | 2026-11-29 | Content comes from the admin and from selected authors (e.g. the teacher). Author accounts are separate from learner identities. Simple permission levels: learner, author, admin. | Teachers need to add content; learner identity stays light. |
| D6 | 2026-11-29 | v1 scoring checks only that the right words were said (transcript vs reference text). Pronunciation and prosody scoring are reserved for later. | Keep v1 small; the design must allow a better scorer later. |
| D7 | 2026-11-29 | No class features in v1 (classes, assignments, student progress for teachers). | Reserved for later. |
| D8 | 2026-11-29 | Learner identity = nickname + browser token. No email, no password. A nickname is required: the app assigns a random one on first visit, and the learner can change it at any time. | Minimal personal data; no sign-up friction. See `adr/008-learner-identity.md`. Revised 2026-11-29 by D46: the nickname is assigned when the visitor presses "Start exercise", not on first visit. |
| D9 | 2026-11-29 | No push towards gamification or competition. Any social or ranking feature stays minimal; the focus is learning. | Product values. |
| D10 | 2026-11-29 | No leaderboard in v1. Each learner sees only their own progress (e.g. best score per segment, history). | Follows from D9. |
| D11 | 2026-11-29 | A lost token (cleared browser, new device) means lost progress. Accepted for v1; no recovery mechanism. | Simplicity. |
| D12 | 2026-11-29 | Authors and the admin sign in with email + magic link (passwordless). No third-party identity provider. | Avoid lock-in to Google; no passwords to manage. Requires an email-sending service (05). |
| D13 | 2026-11-29 | No hard targets on latency, cost or scale. Success = reaching tens of users. | Focus is on learning and exploring. |
| D14 | 2026-11-29 | Authors create exercises segment by segment: they type the reference text and the server generates the reference audio with a server-side TTS of good enough quality. The author can replace it with their own recording. | Content from text alone; a human fallback when the TTS output is not good enough. |
| D15 | 2026-11-29 | The transcript is shown to the learner next to the score, then discarded. Only the score and the timestamp are stored. | Useful feedback with minimal stored data (extends D3). Revised 2026-12-01 by D106: the transcript is shown inside the word diff. |
| D16 | 2026-11-29 | Exercise lifecycle: draft and published only. A draft is visible only to its author; a published exercise is visible to everyone. Retiring = unpublishing back to draft. Learners' past scores on it stay visible in their history. | Prepare content before showing it; withdraw it later; keep it simple. Refined by D20: the admin also sees drafts. |
| D17 | 2026-11-29 | No translations, notes, levels or tags on content in v1. | Reserved for later. |
| D18 | 2026-11-29 | An exercise can be edited only in draft. To change a published one, the author unpublishes it, edits it, and publishes it again. Earlier scores stay as they are, with no versioning. | Simplicity. |
| D19 | 2026-11-29 | The author's own reference audio is recorded in the browser only. No file upload. | Avoid copyrighted material. |
| D20 | 2026-11-29 | Authors manage only their own exercises. The admin can manage every exercise. | Simple ownership. |
| D21 | 2026-11-29 | Draft exercises and their segments can be deleted. Learners' past scores on deleted content stay in their history, marked "no longer available". | Simplest option that keeps learner history intact. |
| D22 | 2026-11-29 | A learner can "forget me": this deletes their nickname, token and all their scores. | Privacy (see O1). Cheap to build. |
| D23 | 2026-11-29 | v1 practice mode is "repeat after": listen, then record. Speaking along with the reference audio is reserved for later. | Simpler; no headphones needed; cleaner transcript. |
| D24 | 2026-11-29 | Practice flow: segments in order, previous/next navigation only (no jumping). Mismatched words are highlighted in the transcript. Moving past the last segment shows a summary with the best score per segment. | Simple UI, useful feedback. Revised 2026-11-29: jumping dropped. Revised 2026-12-01 by D106: the diff is shown on the reference text. |
| D25 | 2026-11-29 | Authors join by admin invitation only. Author and admin sessions last 30 days. | Controlled set of authors. Revised 2026-12-01 by D141: the session is renewed on use. |
| D26 | 2026-11-29 | Admin bootstrap: on first install a setup page asks for the admin email and signs the admin in directly. No passwords anywhere. | No manual DB setup. Revised 2026-11-30 by D74: no email at setup. |
| D27 | 2026-11-29 | Catalogue: a plain list or carousel of published exercises, with a simple search. | Enough for v1. |
| D28 | 2026-11-29 | The starting UI language comes from the browser: Italian if the browser is Italian, English otherwise. The learner can switch at any time. | Sensible default. |
| D29 | 2026-11-29 | Nicknames are checked against offensive-word lists in English and Italian. Assigned nicknames are made from harmless word pairs (e.g. "BlueOtter"). | Learners are minors. Nicknames are not public in v1 (D10), but may become so later. |
| D30 | 2026-11-29 | Setup protection: on first start the server logs a setup URL containing a random secret. Only that URL accepts the admin email. Every other page is disabled until setup is finished. | Only the operator, who can read the logs, can claim admin. |
| D31 | 2026-11-29 | The reference text is always shown during practice. | Simplicity. |
| D32 | 2026-11-29 | The learner can play the reference audio at 0.75× speed. It doesn't affect the score and isn't recorded. | Helps beginners; nothing worth tracking. |
| D33 | 2026-11-29 | A recording stops automatically at 3× the reference audio length. | Bounded uploads and processing. Revised 2026-12-01 by D133: never less than 5 s. |
| D34 | 2026-11-29 | If microphone permission is denied, the app shows a short note saying it is disabled and a button to request it again. No repeated prompts. | Don't bother the user. Revised 2026-12-01 by D137: no button; browsers don't ask again. |
| D35 | 2026-11-29 | Scoring treats equivalent forms as the same word: numbers, contractions, British and US spelling, hyphens. | Learners shouldn't lose points for how speech-to-text writes things. |
| D36 | 2026-11-29 | Scoring compares words, not characters: score = 1 − word error rate, floored at 0. The prototype algorithm is dropped. | Fair, and matches the word highlighting. |
| D37 | 2026-11-29 | The score is shown as a percentage only, coloured red (0–33 %), yellow (34–66 %) or green (67–100 %). At 100 % the word "Perfect" is shown. | Simple, non-competitive feedback. Refined 2026-12-01 by D109: rounded down; colour from the shown value. |
| D38 | 2026-11-29 | When nothing is recognised, no attempt is stored; the learner is asked to try again. | It's not a real attempt. |
| D39 | 2026-11-29 | The catalogue is a list, not a carousel. | Works better on phones and with search. |
| D40 | 2026-11-29 | Exercise score = mean of the learner's best score per segment, with unattempted segments counting 0, shown as e.g. "72 % · 5 / 8 attempted". | One simple number per exercise. |
| D41 | 2026-11-29 | No pagination in v1. | Tens of exercises at most (D13). |
| D42 | 2026-11-29 | A learner with no activity for 12 months is deleted automatically, the same as "forget me". | Data minimisation (O1). |
| D43 | 2026-11-29 | The learner token is kept in an HTTP-only, secure, same-site cookie. The server stores only its hash. | Page scripts can't read it. See `adr/008-learner-identity.md`. |
| D44 | 2026-11-29 | Nicknames are unique, ignoring case: 3–20 characters, letters, digits, spaces, `_` and `-`. They are checked against EN and IT offensive-word lists, including letter swaps. Assigned nicknames get a numeric suffix on collision. | Keeps the door open for a future global leaderboard. Refined 2026-12-01 by D135 (ASCII letters only) and D146 (suffix fits). |
| D45 | 2026-11-29 | The UI language comes from the browser's language preference (`Accept-Language`); when the learner uses the switch, the choice is saved in a language cookie. Emails are sent in the language of whoever asks for them (the admin's language for invitations). | No cookie unless the user explicitly switches (see O1). Revised 2026-11-30. Refined 2026-12-01 by D141: the language cookie lasts 12 months. |
| D46 | 2026-11-29 | The home page shows a short intro and the catalogue; browsing needs no cookie. Opening an exercise shows its title, description and a "Start exercise" button. For a new visitor, pressing it creates the learner (nickname + cookie). No cookie is set before that. Direct links to an exercise work for everyone. | Start is the explicit request for the service, so the cookie is strictly necessary (see O1). Teachers can share exercise links. See `adr/008-learner-identity.md`. |
| D47 | 2026-11-30 | The author chooses a TTS voice per exercise: British or American, male or female. A robotic "Fitter Happier" voice is a future expansion. | Variety of accents. Revised 2026-11-30: Robot voice deferred to keep v1 simple. |
| D48 | 2026-11-30 | Changing a segment's text discards its author recording and regenerates TTS. The author is warned before editing. | The audio must match the text. |
| D49 | 2026-11-30 | Drafts can be practised (preview) by their author and the admin. Preview attempts are scored but not stored. | Check content before publishing. Refined 2026-12-01 by D130: preview uses the normal Start. |
| D50 | 2026-11-30 | Every limit and threshold in the spec is a configurable parameter, listed in appendix A with its default. | Tune without code changes. |
| D51 | 2026-11-30 | Features left out of v1 are collected in appendix B (future expansions). Pasting a whole text and splitting it into segments is one of them. | Keep v1 small without losing ideas. |
| D52 | 2026-11-30 | All reference audio (author recordings and TTS output) has leading and trailing silence trimmed and loudness normalised on the server. | Consistent playback level; recording limit (D33) not inflated by silence. |
| D53 | 2026-11-30 | Magic link: single-use, valid 15 minutes; invitation link valid 7 days; sign-in requests limited to 5 per hour per email and per IP. All configurable. | Reasonable defaults (D50). |
| D54 | 2026-11-30 | A magic link works in any browser (option A). Opening it shows a page with a "Sign in" button; only pressing it uses the link. Same-browser (B) or approve-from-email (C) may come later. | Simplest. The button stops mailbox link scanners from using up the link. See `adr/006-magic-link-any-browser.md`. |
| D55 | 2026-11-30 | When an author is revoked, their exercises stay as they are; only the admin can manage them from then on. | Learners keep the content. Refined 2026-12-01 by D122 (reinstate) and D128 (delete). |
| D56 | 2026-11-30 | Exactly one admin in v1. | Simplicity. |
| D57 | 2026-11-30 | The setup secret is created in memory on every start until setup finishes, and logged. Nothing is persisted. | No state to store or clean up. |
| D58 | 2026-11-30 | Frontend: server-rendered HTML with Go `html/template` and htmx, plus a little plain JavaScript for audio. Nuxt is dropped. Backend on the Go standard library (`net/http`), no Gin. | Simpler stack, one language for most of the app. See `adr/004-frontend-htmx.md`. |
| D59 | 2026-11-30 | The STT engine is pluggable and chosen by the admin from a settings panel. Default: whisper.cpp with `small.en`. | Lets the owner compare engines. Revised 2026-11-30 by D63: the engine sits behind an OpenAI-compatible server, e.g. a whisper-based one with `small.en`. |
| D60 | 2026-11-30 | TTS engines are pluggable and chosen by the admin from the settings panel. v1 candidate: Kokoro. | Lets the owner compare engines. |
| D61 | 2026-11-30 | v1 hosting: the owner's own hardware (Proxmox) behind Cloudflare Tunnel; backups via Proxmox. Move to an EU VPS if demand grows. | No cost to start. See `adr/007-edge-cloudflare-tunnel.md`. |
| D62 | 2026-11-30 | Deployment must work both natively (the Go executable as a system service) and in containers (Podman or Docker). Nothing in the app may assume containers. | Freedom of deployment; Go builds a single executable. |
| D63 | 2026-11-30 | v1 has one engine adapter: the OpenAI-compatible HTTP API, for both STT and TTS. Kyutai and other protocols are future expansions. | One adapter covers many engines. See `adr/005-engine-adapter-openai-api.md`. |
| D64 | 2026-11-30 | The admin maps each of the four voices to a TTS endpoint + voice id. Changing it leaves existing audio alone; a "regenerate all TTS" action is available. | Test engines per voice. Refined 2026-12-01 by D114 (published audio) and D119 (model, API key). |
| D65 | 2026-11-30 | The admin panel controls every runtime setting: engines, SMTP, public URL and all appendix A parameters. Only the listen address and the data directory are given at start, as command-line flags with defaults. No config file, no environment variables. | One place to tune the running app. Revised 2026-11-30 by D75. |
| D66 | 2026-11-30 | Backups are out of scope for this spec. | The owner handles them at the infrastructure level (Proxmox). |
| D67 | 2026-11-30 | Target hardware is CPU-only (Intel N100 for v1). GPU-only engines are future expansions. | Owner's hardware; GPU servers are costly. |
| D68 | 2026-11-30 | No staging environment in v1. | Tens of users; local development is enough. |
| D69 | 2026-11-30 | v1 edge: Cloudflare Tunnel, accepting that Cloudflare decrypts traffic at its edge. Later: dynamic DNS or a VPS, with TLS ending on our own server. | Easiest start; revisit before wider rollout. See `adr/007-edge-cloudflare-tunnel.md`. |
| D70 | 2026-11-30 | ~~The config file is TOML.~~ Superseded by D75: there is no config file. | See `adr/001-config-format-toml.md` (superseded). |
| D71 | 2026-11-30 | SQLite driver: pure Go (`modernc.org/sqlite`), no CGO. | Static executable, simple builds. See `adr/002-sqlite-pure-go-driver.md`. |
| D72 | 2026-11-30 | Reference audio is stored as MP3; processing uses ffmpeg, which is a runtime dependency. Lossless copies are a future expansion. | Plays everywhere. See `adr/003-audio-mp3-and-ffmpeg.md`. |
| D73 | 2026-11-30 | At most 2 transcriptions run at once; others wait up to 30 s. Configurable. | Protects a small CPU. |
| D74 | 2026-11-30 | Setup needs no email: the operator opens the setup URL from the logs, enters the admin email and is signed in directly. SMTP is configured afterwards in the admin panel, with a "send test email" button. Until email works, invitations and magic-link sign-in are disabled with a clear message. | The setup URL already proves the operator; setup works before an email provider is chosen. Lockout recovery: D76. Refined 2026-12-01 by D124: email also needs the public URL. |
| D75 | 2026-11-30 | Startup settings are two command-line flags with defaults: listen address and data directory. No config file. | Two values don't justify a file format. |
| D76 | 2026-11-30 | Admin lockout recovery: a command-line command (e.g. `speech-shadowing admin-login`) prints a single-use admin sign-in link to the terminal, valid 15 minutes. It works while the server is running. | Only someone with shell access can use it, the same trust as reading the setup URL in the logs. Avoids losing data if email breaks. Refined 2026-12-01 by D124: prints only the path without a public URL. |
| D77 | 2026-11-30 | Attempts keep a copy of the exercise title and segment text. Deleting content clears the attempt's reference; history shows the copy next to "no longer available". | Simpler than soft deletion; no deleted data kept around. Refined 2026-12-01 by D111: deleted content is grouped by these copies. |
| D78 | 2026-11-30 | Schema conventions: integer IDs, Unix-seconds UTC timestamps, secrets stored as SHA-256 hashes, schema version in `PRAGMA user_version`. | Simple and standard for SQLite. |
| D79 | 2026-11-30 | No TTS jobs table: the worker picks segments whose audio is `pending`. | Survives restarts for free. |
| D80 | 2026-11-30 | Rate-limit counters are kept in memory and reset on restart. | Single instance; less data stored. |
| D81 | 2026-11-30 | An exercise's language is a code (e.g. `en`), not a table. | Adding a language needs code anyway (normalisation). |
| D82 | 2026-11-30 | Code in the spec (e.g. the SQL schema) is a v1 baseline. Implementers copy it as the starting point (e.g. the first migration). After that, the code is the source of truth; later changes are recorded as decisions, not by editing the spec's code. Binding: tables, columns, constraints, delete behaviour. Free: indexes, exact syntax, how migrations are split. | Precise contracts for agents, without two sources of truth. |
| D83 | 2026-11-30 | Route conventions: a URL returns the full page, or only the changing fragment when htmx asks (`HX-Request`); pages work without JavaScript except recording. Only GET and POST, with actions in the path. CSRF: `SameSite=Lax` cookies plus an `Origin`/`Sec-Fetch-Site` check on every POST, no tokens. | Progressive enhancement; simple forms; modern CSRF defence. Refined 2026-12-01 by D124: `Origin` is compared with `Host`. |
| D84 | 2026-11-30 | Practice URLs address segments by position (`/exercises/{id}/segments/{n}`). | Stable for learners (published exercises can't change, D18); readable. |
| D85 | 2026-11-30 | While TTS audio is pending, the author's page polls a status fragment every 2 s until ready or failed. | Simple; only authors, only briefly. |
| D86 | 2026-11-30 | An "About" page (`/about`), linked from the footer: privacy notes, contacts, a note about the author. | One place for the information users and parents need (O1). |
| D87 | 2026-11-30 | Word diff: wrong words underlined in red with what was heard next to them; missed words struck through in grey; extra words in italics. Never colour alone. | Readable and accessible. |
| D88 | 2026-11-30 | The server listens on `127.0.0.1:8080` by default; containers pass `0.0.0.0:8080`. | Nothing exposed by accident; works with a local Cloudflare Tunnel. |
| D89 | 2026-11-30 | Graceful shutdown: running requests get up to 30 s. Logs: Go `log/slog`, text format, standard output. | Standard and simple. |
| D90 | 2026-11-30 | Style: a classless stylesheet (Pico.css to start) plus one small stylesheet of our own. Templates use semantic HTML and only our own classes, never the framework's classes or special attributes, so the classless sheet can be swapped by replacing one file. | Clean templates, no build step, not tied to one framework. |
| D91 | 2026-11-30 | The About page content is static, part of the app. Changing it means a new release. | Simplicity. |
| D92 | 2026-11-30 | Soft performance goals: pages under 300 ms; score within 10 s for up to 10 s of speech; TTS within 30 s per segment. Checked on the v1 hardware. | Guides the choice of model size. |
| D93 | 2026-11-30 | Logs contain no IP addresses, nicknames or emails. | Keeps logs out of the privacy question. |
| D94 | 2026-11-30 | Recordings are limited to 5 MB per upload. A failed TTS job is retried once automatically. | Safety margin; transient engine errors. |
| D95 | 2026-11-30 | Tests are lean: few, readable, covering the core and where they're worth it. No coverage targets. | Tests should earn their keep. |
| D96 | 2026-11-30 | Performance is measured with the admin "Test" buttons, which show elapsed time, and by logging the duration and audio length of every transcription and TTS job. No separate benchmark tool. | Measures real use at no extra cost. |
| D97 | 2026-11-30 | Accessibility: aim for WCAG 2.1 AA, without a formal audit. The About page mentions it. | Usual target; honest about not being certified. |
| D98 | 2026-11-30 | Browser testing: a manual checklist, sent to testers, who report device and browser with their feedback. Automated browser tests are a future expansion. | Lean testing (D95); real devices. |
| D99 | 2026-11-30 | `Referrer-Policy: no-referrer` on every page. The language switch form carries the current page in a hidden field to return to it. | Sign-in tokens are in URLs; the Referer header can't be relied on. Revised 2026-12-01 by D148: `same-origin`. |
| D100 | 2026-11-30 | v1 starts fresh in a new layout: the prototype code is removed (it stays in git history and tag `v0.1.0-prototype`). | The stack changed almost entirely. |
| D101 | 2026-11-30 | CI in v1 (GitHub Actions: build, vet, tests on every push and PR) and automated releases on version tags: Linux amd64/arm64 binaries with checksums, and a container image. | Catch broken PRs early; easy installs. |
| D102 | 2026-11-30 | A native install script for `curl \| bash`: downloads and verifies a release, installs ffmpeg, creates a system user and data directory, installs its own systemd unit. Re-running upgrades. | One-command install on the owner's machines. |
| D103 | 2026-11-30 | A project README with GitHub status badges (CI, release, licence, Go version), quick install and links. | First impression and entry point. |
| D104 | 2026-11-30 | Milestones M0–M4 as in 08, content before practice; one task = one branch = one PR, reviewed by the owner. | Testers need content; small reviewable steps. |
| D105 | 2026-12-01 | Licence: MIT (kept from the first commit). Third-party parts keep their own licences: ffmpeg in the container image ships with its licence files; word lists under Creative Commons are credited in a NOTICE file. | Simplest and most open; fits a learning and educational project. Extended 2026-12-01 by D140: NOTICE covers every bundled part. |
| D106 | 2026-12-01 | The result shows the reference text with the word diff (wrong words with what was heard, missed words, extra words in place). The transcript is not shown separately. | The learner sees their errors against the text they read. |
| D107 | 2026-12-01 | Scoring and alignment work on normalised words; each keeps a link to the original word it came from. The diff marks original words: a word is matched only if all its normalised words match. | The score is fair to equivalent forms; the diff looks like the text the learner read. |
| D108 | 2026-12-01 | An ambiguous contraction ("he's", "I'd") matches any of its expansions. | The learner shouldn't lose points for a valid reading. |
| D109 | 2026-12-01 | The score percentage is rounded down; the colour comes from the percentage shown; "Perfect" (100 %) appears only for a perfect score. | What the learner sees is consistent. |
| D110 | 2026-12-01 | A segment text with no words after normalisation is rejected on save. Reference audio that is empty after trimming silence is rejected too: an author recording is not kept; TTS output marks the segment failed. | Avoids a score divided by zero and silent reference audio. |
| D111 | 2026-12-01 | History groups deleted content by the copied title and text. Deleted exercises with the same title merge; they show best scores per segment, no exercise score. | No schema change; rare case. |
| D112 | 2026-12-01 | My progress shows the current title and text of content that still exists; the copies are used only for deleted content. | Matches what the learner will practise next. |
| D113 | 2026-12-01 | Reference audio files no segment refers to are deleted by the daily cleanup job. | One simple place; pages already open keep working until then. |
| D114 | 2026-12-01 | "Regenerate all TTS" keeps a published segment's current audio until the new file is ready; on failure the old audio stays and the failure is logged. | Learners never find audio missing. |
| D115 | 2026-12-01 | While a segment's TTS is generating, its text, recording and audio source can't be changed, nor the exercise's voice. | No stale TTS result can overwrite newer content; generating is short. |
| D116 | 2026-12-01 | A segment whose TTS failed can get an author recording. | The author isn't stuck while the TTS engine is down. |
| D117 | 2026-12-01 | One TTS job runs at a time, alongside transcriptions, with no priority. Configurable. | Simple; TTS is rare compared with practice. |
| D118 | 2026-12-01 | One timeout for every external call (STT, TTS, ffmpeg, SMTP): 60 s, configurable. A timeout counts as a failure. | Nothing hangs forever; one parameter is enough. |
| D119 | 2026-12-01 | Each TTS voice maps to endpoint + model + voice id. STT and each TTS endpoint take an optional API key (Bearer token), stored like the SMTP password. | The OpenAI speech API needs a model; some endpoints need a key. |
| D120 | 2026-12-01 | "New exercise" opens a form (title, description, voice; default British female); saving creates the draft. | The title is required; no placeholder drafts. |
| D121 | 2026-12-01 | Account sessions, sign-out and role checks move from T11 to T09. | Setup and the settings panel need a signed-in admin. |
| D122 | 2026-12-01 | Sign-in links of a revoked account don't work, and revocation deletes its unused links. The admin can reinstate a revoked author. | Revocation is effective; mistakes can be undone. |
| D123 | 2026-12-01 | The "test email succeeded" flag is stored in the settings and cleared when the SMTP settings are saved. | Survives restarts; a changed configuration must be tested again. |
| D124 | 2026-12-01 | Email features need the public URL as well as a successful test email. `admin-login` prints only the path when the public URL isn't set. The CSRF check compares `Origin` with the request's `Host`. | Emailed links need an absolute URL; the CSRF check works from the first request. |
| D125 | 2026-12-01 | `CF-Connecting-IP` is always trusted for the client IP. The operator guide says not to expose the app's port directly. | Faking it only gets around the per-IP sign-in limit; no setting needed. |
| D126 | 2026-12-01 | STT has no language setting: the adapter sends the exercise's language (`en` in v1, not shown in the UI). Choosing an exercise's language is a future expansion. | One source of truth for language; ready for more languages. |
| D127 | 2026-12-01 | Setup is finished when an admin account exists. | No extra flag to keep in sync. |
| D128 | 2026-12-01 | The admin can delete a revoked account that has no exercises, with its sessions and links. | Authors' emails needn't be kept forever. |
| D129 | 2026-12-01 | A new sign-in, invitation or recovery link deletes the account's older unused links. A failed invitation email keeps the invited account for a resend. | Only one live link per account; simple retries. |
| D130 | 2026-12-01 | Preview uses the normal Start, which creates a learner if missing. Preview attempts aren't stored, so the summary doesn't show them. On a published exercise, "Preview" is normal practice. | One practice flow; no special cases. |
| D131 | 2026-12-01 | Dates are shown in the Europe/Rome time zone for everyone. Per-learner time zones are a future expansion. | Main audience; no JavaScript needed. |
| D132 | 2026-12-01 | The server rechecks a learner recording after conversion: longer than the limit plus 1 s, or shorter than 0.5 s once silence is trimmed, is rejected as "too short". | Browser checks can be bypassed; one silence rule. |
| D133 | 2026-12-01 | A learner recording may last 3× the reference length, but at least 5 s. Configurable. | Children need time to start speaking after short references. |
| D134 | 2026-12-01 | No limits on learners or attempts per client in v1. | Tens of users; the transcription queue bounds CPU use. |
| D135 | 2026-12-01 | Nicknames use ASCII letters only (plus digits, spaces, `_`, `-`); spaces are trimmed and collapsed. | SQLite `NOCASE` ignores case only for ASCII. |
| D136 | 2026-12-01 | Migrations and web files live under `internal/`, each folder with its own embed file. | Go can't embed files from parent folders. |
| D137 | 2026-12-01 | When the microphone is blocked, the note explains how to allow it in the browser's site settings and reload. No "ask again" button. | Browsers don't prompt again after a denial. |
| D138 | 2026-12-01 | The spec warns implementers about three traps: htmx hides error replies unless configured; the CSP must allow `blob:` media and forbid injected styles; distribution ffmpeg builds may lack MP3 encoding or AAC decoding. | Obvious implementations fail silently here. |
| D139 | 2026-12-01 | Appendix A gains the recovery link validity, TTS automatic retries and the TTS status polling interval. | D50: every limit is configurable. |
| D140 | 2026-12-01 | `NOTICE` lists every third-party part bundled in the executable or the container image, with its licence text. Each new bundled dependency adds its entry. | MIT and BSD licences require their notices in binary distributions. Extends D105. |
| D141 | 2026-12-01 | The account session (30 days) is renewed on use. The language cookie lasts 12 months. | An active author isn't signed out mid-term. |
| D142 | 2026-12-01 | Every publish, including a republish, sets `published_at`, so a republished exercise moves to the top of the catalogue. | Shows learners that the content changed. |
| D143 | 2026-12-01 | `/healthz` works in setup mode too. | Monitoring sees the app as up while it waits for setup. Revised 2026-12-01 by D149: the path is `/health`. |
| D144 | 2026-12-01 | In the Busy and Error states, Retry sends the same recording again; Record starts a new take. | The learner doesn't have to repeat a good take. |
| D145 | 2026-12-01 | SMTP settings have a security choice, STARTTLS or TLS (default STARTTLS); unencrypted SMTP isn't offered. | Providers use one or the other; credentials never travel in clear. |
| D146 | 2026-12-01 | Assigned nicknames: adjective + animal is at most 16 characters, so a suffix of up to 4 digits fits in 20. | Assigned nicknames always meet the length rule. |
| D147 | 2026-12-01 | Request logs hide tokens in `/auth/` and `/setup/` paths. The operator guide shows `admin-login` run as the service user with its data directory. | No secrets in logs; the command needs the service's database and permissions. |
| D148 | 2026-12-01 | `Referrer-Policy: same-origin` on every page, instead of `no-referrer`. | With `no-referrer`, browsers send `Origin: null` on the site's own POSTs, so the CSRF check (D83) would rely on `Sec-Fetch-Site` alone, which Safari 16.0–16.3 lacks. `same-origin` still never sends the Referer (and tokens) to other sites. |
| D149 | 2026-12-01 | The health check path is `/health`, not `/healthz`. | The `z` suffix is a Kubernetes convention; the app doesn't use Kubernetes. |
| D150 | 2026-12-01 | Donations (e.g. Ko-fi) are a future expansion: a plain link on the About page or in the footer, aimed at adults. No widget, no prompts while practising. | The owner wants to accept donations later; learners are minors and pages load nothing from other sites. |

## Open issues

| #  | Issue | Owner | Notes |
|----|-------|-------|-------|
| O1 | Privacy and legal compliance (GDPR, ePrivacy/cookies, minors, voice processing, nicknames). | Project owner | Waiting for professional advice. The spec assumes D3 + D8 as the baseline. To ask: is the learner cookie (D43) strictly necessary, so that no consent banner is needed? Also: Cloudflare Tunnel decrypts traffic, including learner recordings, at its edge (D61). Also: is the language cookie (D45) a technical cookie? Also: terms of use for authors' content (what authors allow the service to do with their exercises and recordings). |
