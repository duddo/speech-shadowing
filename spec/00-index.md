# Speech Shadowing — Specification

Status legend: `todo` · `draft` · `review` · `done`

The spec is written top-down: each section builds on the previous ones.
One file per section; this index tracks structure and progress.

| #  | Section                         | File                          | Status |
|----|---------------------------------|-------------------------------|--------|
| 01 | Vision and scope                | `01-vision-scope.md`          | review |
| 02 | Core concepts and glossary      | `02-concepts.md`              | review |
| 03 | User journeys                   | `03-user-journeys.md`         | review |
| 04 | Functional requirements         | `04-functional/`              | review |
| 05 | Architecture                    | `05-architecture.md`          | todo   |
| 06 | Detailed contracts              | `06-contracts/`               | todo   |
| 07 | Non-functional requirements     | `07-non-functional.md`        | todo   |
| 08 | Delivery plan                   | `08-delivery-plan.md`         | todo   |
| A  | Appendix: configurable parameters | `A-parameters.md`           | draft  |
| B  | Appendix: future expansions     | `B-future.md`                 | draft  |

## Section outlines

### 01 — Vision and scope
- Problem statement
- Target users
- Goals and non-goals of v1
- Success criteria

### 02 — Core concepts and glossary
- Domain entities (e.g. exercise, segment, attempt, score) and their relationships
- Glossary of terms used throughout the spec

### 03 — User journeys
- Per role (learner, author/admin, ...): main flows, step by step

### 04 — Functional requirements (one file per feature)
- Practice loop (listen, record, submit, feedback)
- Scoring and feedback
- Content management
- Accounts and authentication
- Progress and history

### 05 — Architecture
- Components and responsibilities
- External services (STT, TTS, scoring)
- Data storage (DB, audio files)
- Deployment and environments

### 06 — Detailed contracts
- HTTP API
- Data schema
- UI screens and states

### 07 — Non-functional requirements
- Latency, cost, scalability
- Privacy and retention of voice data
- Security, observability, accessibility, browser support

### 08 — Delivery plan
- Milestones
- Task breakdown for implementing agents
- Acceptance criteria per task

## Decision log

Decisions made during spec writing, with a short rationale.

| #  | Date | Decision | Rationale |
|----|------|----------|-----------|
| D1 | 2026-11-28 | Final target is the general public, with a staged rollout: friends (testers), then one English teacher, then everyone. Main persona: young Italian students of scuola secondaria di primo grado (ages ~11–14), not exclusively. | Real-world use and feedback before opening up; the owner knows this audience. |
| D2 | 2026-11-28 | English is the only target language. Language must not be hard-coded, so others can be added later. | Owner can evaluate English pronunciation only; keep expansion possible. |
| D3 | 2026-11-29 | Learner recordings are never stored: they are deleted right after scoring. Only the score (and possibly the transcript) is kept, tied to the learner. | Simplicity and privacy, since learners can be minors. |
| D4 | 2026-11-29 | The UI is bilingual, Italian and English, with a button to switch. | Main persona is Italian; English for everyone else. |
| D5 | 2026-11-29 | Content comes from the admin and from selected authors (e.g. the teacher). Author accounts are separate from learner identities. Simple permission levels: learner, author, admin. | Teachers need to add content; learner identity stays light. |
| D6 | 2026-11-29 | v1 scoring checks only that the right words were said (transcript vs reference text). Pronunciation and prosody scoring are reserved for later. | Keep v1 small; the design must allow a better scorer later. |
| D7 | 2026-11-29 | No class features in v1 (classes, assignments, student progress for teachers). | Reserved for later. |
| D8 | 2026-11-29 | Learner identity = nickname + browser token. No email, no password. A nickname is required: the app assigns a random one on first visit, and the learner can change it at any time. | Minimal personal data; no sign-up friction. |
| D9 | 2026-11-29 | No push towards gamification or competition. Any social or ranking feature stays minimal; the focus is learning. | Product values. |
| D10 | 2026-11-29 | No leaderboard in v1. Each learner sees only their own progress (e.g. best score per segment, history). | Follows from D9. |
| D11 | 2026-11-29 | A lost token (cleared browser, new device) means lost progress. Accepted for v1; no recovery mechanism. | Simplicity. |
| D12 | 2026-11-29 | Authors and the admin sign in with email + magic link (passwordless). No third-party identity provider. | Avoid lock-in to Google; no passwords to manage. Requires an email-sending service (05). |
| D13 | 2026-11-29 | No hard targets on latency, cost or scale. Success = reaching tens of users. | Focus is on learning and exploring. |
| D14 | 2026-11-29 | Authors create exercises segment by segment: they type the reference text and the server generates the reference audio with a server-side TTS of good enough quality. The author can replace it with their own recording. | Content from text alone; a human fallback when the TTS output is not good enough. |
| D15 | 2026-11-29 | The transcript is shown to the learner next to the score, then discarded. Only the score and the timestamp are stored. | Useful feedback with minimal stored data (extends D3). |
| D16 | 2026-11-29 | Exercise lifecycle: draft and published only. A draft is visible only to its author; a published exercise is visible to everyone. Retiring = unpublishing back to draft. Learners' past scores on it stay visible in their history. | Prepare content before showing it; withdraw it later; keep it simple. |
| D17 | 2026-11-29 | No translations, notes, levels or tags on content in v1. | Reserved for later. |
| D18 | 2026-11-29 | An exercise can be edited only in draft. To change a published one, the author unpublishes it, edits it, and publishes it again. Earlier scores stay as they are, with no versioning. | Simplicity. |
| D19 | 2026-11-29 | The author's own reference audio is recorded in the browser only. No file upload. | Avoid copyrighted material. |
| D20 | 2026-11-29 | Authors manage only their own exercises. The admin can manage every exercise. | Simple ownership. |
| D21 | 2026-11-29 | Draft exercises and their segments can be deleted. Learners' past scores on deleted content stay in their history, marked "no longer available". | Simplest option that keeps learner history intact. |
| D22 | 2026-11-29 | A learner can "forget me": this deletes their nickname, token and all their scores. | Privacy (see O1). Cheap to build. |
| D23 | 2026-11-29 | v1 practice mode is "repeat after": listen, then record. Speaking along with the reference audio is reserved for later. | Simpler; no headphones needed; cleaner transcript. |
| D24 | 2026-11-29 | Practice flow: segments in order, previous/next navigation only (no jumping). Mismatched words are highlighted in the transcript. Moving past the last segment shows a summary with the best score per segment. | Simple UI, useful feedback. Revised 2026-11-29: jumping dropped. |
| D25 | 2026-11-29 | Authors join by admin invitation only. Author and admin sessions last 30 days. | Controlled set of authors. |
| D26 | 2026-11-29 | Admin bootstrap: on first install a setup page asks for the admin email. Then the admin signs in by magic link like everyone else. No passwords anywhere. | Consistent with D12; no manual DB setup. |
| D27 | 2026-11-29 | Catalogue: a plain list or carousel of published exercises, with a simple search. | Enough for v1. |
| D28 | 2026-11-29 | The starting UI language comes from the browser: Italian if the browser is Italian, English otherwise. The learner can switch at any time. | Sensible default. |
| D29 | 2026-11-29 | Nicknames are checked against offensive-word lists in English and Italian. Assigned nicknames are made from harmless word pairs (e.g. "BlueOtter"). | Learners are minors. Nicknames are not public in v1 (D10), but may become so later. |
| D30 | 2026-11-29 | Setup protection: on first start the server logs a setup URL containing a random secret. Only that URL accepts the admin email. Every other page is disabled until setup is finished. | Only the operator, who can read the logs, can claim admin. |
| D31 | 2026-11-29 | The reference text is always shown during practice. | Simplicity. |
| D32 | 2026-11-29 | The learner can play the reference audio at 0.75× speed. It doesn't affect the score and isn't recorded. | Helps beginners; nothing worth tracking. |
| D33 | 2026-11-29 | A recording stops automatically at 3× the reference audio length. | Bounded uploads and processing. |
| D34 | 2026-11-29 | If microphone permission is denied, the app shows a short note saying it is disabled and a button to request it again. No repeated prompts. | Don't bother the user. |
| D35 | 2026-11-29 | Scoring treats equivalent forms as the same word: numbers, contractions, British and US spelling, hyphens. | Learners shouldn't lose points for how speech-to-text writes things. |
| D36 | 2026-11-29 | Scoring compares words, not characters: score = 1 − word error rate, floored at 0. The prototype algorithm is dropped. | Fair, and matches the word highlighting. |
| D37 | 2026-11-29 | The score is shown as a percentage only, coloured red (0–33 %), yellow (34–66 %) or green (67–100 %). At 100 % the word "Perfect" is shown. | Simple, non-competitive feedback. |
| D38 | 2026-11-29 | When nothing is recognised, no attempt is stored; the learner is asked to try again. | It's not a real attempt. |
| D39 | 2026-11-29 | The catalogue is a list, not a carousel. | Works better on phones and with search. |
| D40 | 2026-11-29 | Exercise score = mean of the learner's best score per segment, with unattempted segments counting 0, shown as e.g. "72 % · 5 / 8 attempted". | One simple number per exercise. |
| D41 | 2026-11-29 | No pagination in v1. | Tens of exercises at most (D13). |
| D42 | 2026-11-29 | A learner with no activity for 12 months is deleted automatically, the same as "forget me". | Data minimisation (O1). |
| D43 | 2026-11-29 | The learner token is kept in an HTTP-only, secure, same-site cookie. The server stores only its hash. | Page scripts can't read it. |
| D44 | 2026-11-29 | Nicknames are unique, ignoring case: 3–20 characters, letters, digits, spaces, `_` and `-`. They are checked against EN and IT offensive-word lists, including letter swaps. Assigned nicknames get a numeric suffix on collision. | Keeps the door open for a future global leaderboard. |
| D45 | 2026-11-29 | The UI language choice is remembered in the browser. Emails are sent in the language of whoever asks for them (the admin's language for invitations). | Simple; same behaviour for learners and accounts. |
| D46 | 2026-11-29 | The home page shows a short intro and the catalogue; browsing needs no cookie. Opening an exercise shows its title, description and a "Start exercise" button. For a new visitor, pressing it creates the learner (nickname + cookie). No cookie is set before that. Direct links to an exercise work for everyone. | Start is the explicit request for the service, so the cookie is strictly necessary (see O1). Teachers can share exercise links. |
| D47 | 2026-11-30 | The author chooses a TTS voice per exercise: British or American, male or female. Plus one deliberately robotic voice, for fun (a nod to "Fitter Happier", 1997). | Variety of accents; a bit of humour. |
| D48 | 2026-11-30 | Changing a segment's text discards its author recording and regenerates TTS. The author is warned before editing. | The audio must match the text. |
| D49 | 2026-11-30 | Drafts can be practised (preview) by their author and the admin. Preview attempts are scored but not stored. | Check content before publishing. |
| D50 | 2026-11-30 | Every limit and threshold in the spec is a configurable parameter, listed in appendix A with its default. | Tune without code changes. |
| D51 | 2026-11-30 | Features left out of v1 are collected in appendix B (future expansions). Pasting a whole text and splitting it into segments is one of them. | Keep v1 small without losing ideas. |
| D52 | 2026-11-30 | All reference audio (author recordings and TTS output) has leading and trailing silence trimmed and loudness normalised on the server. | Consistent playback level; recording limit (D33) not inflated by silence. |
| D53 | 2026-11-30 | Magic link: single-use, valid 15 minutes; invitation link valid 7 days; sign-in requests limited to 5 per hour per email and per IP. All configurable. | Reasonable defaults (D50). |
| D54 | 2026-11-30 | A magic link works in any browser (option A). Opening it shows a page with a "Sign in" button; only pressing it uses the link. Same-browser (B) or approve-from-email (C) may come later. | Simplest. The button stops mailbox link scanners from using up the link. |
| D55 | 2026-11-30 | When an author is revoked, their exercises stay as they are; only the admin can manage them from then on. | Learners keep the content. |
| D56 | 2026-11-30 | Exactly one admin in v1. | Simplicity. |
| D57 | 2026-11-30 | The setup secret is created in memory on every start until setup finishes, and logged. Nothing is persisted. | No state to store or clean up. |

## Open issues

| #  | Issue | Owner | Notes |
|----|-------|-------|-------|
| O1 | Privacy and legal compliance (GDPR, ePrivacy/cookies, minors, voice processing, nicknames). | Project owner | Waiting for professional advice. The spec assumes D3 + D8 as the baseline. To ask: is the learner cookie (D43) strictly necessary, so that no consent banner is needed? |
