# ADR 008 — Learner identity: nickname and cookie, created on Start

Date: 2026-11-30 · Status: accepted · Decisions: D8, D11, D43, D44, D45, D46

## Context

Learners are mostly Italian children aged ~11–14 (D1). Under GDPR, Italy
requires parental consent for under-14s when a service relies on consent;
under ePrivacy, non-technical cookies need a consent banner. Progress must be
kept per learner (D10). The owner wants the service simple, with minimal
personal data (D3). Teachers will share links to exercises.

## Options considered

- **Accounts with email + password**: personal data from minors, consent
  questions, password handling. Rejected.
- **Sign in with Google**: we'd receive email and name; under-14 Google
  accounts are parent-supervised (Family Link), which may block third-party
  sign-in; adds a third party. Rejected (also lock-in, D12).
- **Nickname + browser token**: no email, no password, pseudonymous. Lost if
  the browser storage is cleared (D11). Chosen.

Where to keep the token:
- **localStorage**: readable by any script on the page.
- **HTTP-only cookie**: invisible to scripts, sent automatically. Chosen
  (D43).

When to create the learner:
- **On first visit**: a cookie before the user asked for anything; harder to
  justify as strictly necessary; database rows for bots.
- **Landing page with Start, before the catalogue**: breaks links shared by
  teachers.
- **On "Start exercise"**: browsing needs no cookie; pressing Start is the
  explicit request for the service. Chosen (D46).

## Decision

A learner is a unique nickname (D44) plus a random token in an HTTP-only
cookie, created when the visitor first presses "Start exercise". The UI
language comes from `Accept-Language`; a language cookie is set only when the
user presses the switch (D45).

## Consequences

- No cookie at all until an explicit action (Start, language switch). Whether
  both cookies count as technical, needing no banner, is part of O1.
- Lost token = lost progress, accepted for v1 (D11).
- Unique nicknames leave room for a future leaderboard.
