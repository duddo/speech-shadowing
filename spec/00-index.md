# Speech Shadowing — Specification

Status legend: `todo` · `draft` · `review` · `done`

The spec is written top-down: each section builds on the previous ones.
One file per section; this index tracks structure and progress.

| #  | Section                         | File                          | Status |
|----|---------------------------------|-------------------------------|--------|
| 01 | Vision and scope                | `01-vision-scope.md`          | review |
| 02 | Core concepts and glossary      | `02-concepts.md`              | todo   |
| 03 | User journeys                   | `03-user-journeys.md`         | todo   |
| 04 | Functional requirements         | `04-functional/`              | todo   |
| 05 | Architecture                    | `05-architecture.md`          | todo   |
| 06 | Detailed contracts              | `06-contracts/`               | todo   |
| 07 | Non-functional requirements     | `07-non-functional.md`        | todo   |
| 08 | Delivery plan                   | `08-delivery-plan.md`         | todo   |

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

## Open issues

| #  | Issue | Owner | Notes |
|----|-------|-------|-------|
| O1 | Privacy and legal compliance (GDPR, minors, voice processing, nicknames). | Project owner | Waiting for professional advice. The spec assumes D3 + D8 as the baseline. |
