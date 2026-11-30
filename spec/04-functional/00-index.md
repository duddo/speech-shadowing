# 04 — Functional requirements

Status: review

One file per feature. Each requirement has:
- an ID: `FR-<AREA>-<NN>`, e.g. `FR-PRA-01`;
- a statement using **must** / **should** / **may**;
- references to decisions (Dx) and journeys (Lx, Ax, ADx);
- acceptance criteria where useful.

| Area | File | Covers | Status |
|------|------|--------|--------|
| PRA | `01-practice.md` | Listening, recording, submitting, feedback display (L3) | review |
| SCO | `02-scoring.md` | Speech-to-text, normalisation, score, word diff (D6, D15) | review |
| CAT | `03-catalogue.md` | Catalogue list, search (L2, D27) | review |
| PRG | `04-progress.md` | Learner history and best scores (L4, D10, D21) | review |
| LRN | `05-learner-identity.md` | Nickname, token, forget me (L1, L5, L6, D8, D22, D29) | review |
| AUT | `06-authoring.md` | Exercises, segments, TTS, author recording, lifecycle (A2–A4, D14–D21) | review |
| ACC | `07-accounts.md` | Magic link, sessions, invitations, roles, setup (A1, AD1, AD3, D25, D26, D30) | review |
| I18N | `08-i18n.md` | Bilingual UI, switch, default language (D4, D28) | review |
