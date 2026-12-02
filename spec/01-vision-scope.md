# 01 — Vision and scope

Status: done

## Problem statement

Learners of English can improve their pronunciation through *shadowing*:
listening to a native speaker and repeating right away, imitating the sounds,
rhythm and intonation. Doing this alone gives no feedback. Speech Shadowing is a
web app that plays reference audio, records the learner and gives feedback on
how close the attempt is.

## Target users

Rollout stages (D1):

1. **Testers**: a small group of friends.
2. **Pilot**: one English teacher, presumably with their students.
3. **Public**: anyone.

Primary persona: an Italian student of *scuola secondaria di primo grado*
(ages ~11–14), learning English at school. Other learners are welcome.

Users can be minors. This drives the privacy choices: recordings are not stored
(D3), and learner identity is kept as light as possible (D8).

### Roles (D5)

- **Learner**: practises and gets scores. Nickname + token (D8).
- **Author**: an account that creates content, e.g. the teacher. Separate from
  learner identities: an author who practises does so as a learner. Signs in
  with email + magic link (D12).
- **Admin**: everything, including granting the author role.

## Language

English is the only target language (D2). The data model, the speech-to-text
and TTS configuration, and the scoring are language-parameterised, so another
language can be added without a redesign.

The UI is bilingual, Italian and English, with a switch (D4).

## Goals (v1)

- Practice loop: listen to a segment, record a repetition, get a score.
- Score = did you say the right words (D6).
- Recordings deleted right after scoring (D3).
- Content created by the admin and by authors (D5).
- Bilingual UI (D4).
- Personal progress: best score per segment and history (D10).

## Non-goals (v1)

- Target languages other than English (D2).
- Pronunciation and prosody scoring (D6).
- Class features: classes, assignments, teacher dashboards (D7).
- Storing learner recordings (D3).
- Leaderboards and other competitive features (D9, D10).
- Recovering learner progress across browsers or devices (D11).
- Third-party sign-in such as Google (D12).

## Learner identity (D8)

- Nickname + browser token; no email, no password.
- A random nickname is assigned when the visitor first presses "Start
  exercise" (D46), and can be changed at any time.
- Cookies are technical, so no consent banner (D151). Consent for under-14s
  using AI is still open (O1), pending professional advice.
- A lost token means lost progress; accepted for v1 (D11).

## Values (D9)

Learning comes first. No push towards gamification or competition.

## Success criteria (D13)

No hard numbers for now; the project is about learning and exploring.

- **Testers**: the full loop (listen, record, score) works on the main desktop
  and mobile browsers.
- **Pilot**: the teacher creates their own content without help, and students
  use it.
- **Public**: success is reaching tens of active learners.
