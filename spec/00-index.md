# Speech Shadowing — Specification

Status legend: `todo` · `draft` · `review` · `done`

The spec is written top-down: each section builds on the previous ones.
One file per section; this index tracks structure and progress.

| #  | Section                         | File                          | Status |
|----|---------------------------------|-------------------------------|--------|
| 01 | Vision and scope                | `01-vision-scope.md`          | done   |
| 02 | Core concepts and glossary      | `02-concepts.md`              | done   |
| 03 | User journeys                   | `03-user-journeys.md`         | done   |
| 04 | Functional requirements         | `04-functional/`              | done   |
| 05 | Architecture                    | `05-architecture.md`          | done   |
| 06 | Detailed contracts              | `06-contracts/`               | done   |
| 07 | Non-functional requirements     | `07-non-functional.md`        | done   |
| 08 | Delivery plan                   | `08-delivery-plan.md`         | done   |
| A  | Appendix: configurable parameters | `A-parameters.md`           | done   |
| B  | Appendix: future expansions     | `B-future.md`                 | done   |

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
- Command line
- Emails

### 07 — Non-functional requirements
- Latency, cost, scalability
- Privacy and retention of voice data
- Security, observability, accessibility, browser support

### 08 — Delivery plan
- Milestones
- Task breakdown for implementing agents
- Acceptance criteria per task

## Decisions

- `decisions.md`: decision log (Dx) and open issues (Ox).
- `adr/`: architecture decision records, for choices with real alternatives.
- `security/`: security analysis, not requirements. `THREAT-MODEL.md` (threats and mitigations) and `AUDIT-REPORT.md` (audit findings).
