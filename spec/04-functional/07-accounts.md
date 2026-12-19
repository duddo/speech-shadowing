# 04.07 — Accounts (ACC)

Status: done

Covers journeys A1, AD1, AD3 (D5, D12, D25, D26, D30, D53–D57, D74, D76). Limits are
configurable; defaults in appendix A (D50).

## Account

- **FR-ACC-01**: An account has an email (unique, ignoring case), a role
  (`author` or `admin`), a status (`invited`, `active` or `revoked`) and the
  time of the last sign-in.
- **FR-ACC-02**: Accounts are separate from learners (D5). An author who
  practises does so as a learner, with the learner cookie.

## Sign-in by magic link

- **FR-ACC-03**: The sign-in page asks for an email. The response is always
  "If this email belongs to an account, we've sent a link", so nobody can
  find out which emails have accounts.
- **FR-ACC-04**: A link is sent only to `invited` or `active` accounts. It
  carries a random token of at least 128 bits; the server stores only its
  hash. It is single-use and valid for 15 minutes (D53). A new link for an
  account (sign-in, invitation, recovery) deletes its older unused links
  (D129).
- **FR-ACC-05**: Requests are limited to 5 per hour per email and per IP
  address (D53).
- **FR-ACC-06**: The link works in any browser, not only the one that asked
  for it (D54).
- **FR-ACC-07**: Opening the link shows a page with a "Sign in" button. Loading
  the page doesn't use the link; only pressing the button does. This way,
  mailbox scanners that open links automatically don't use it up (D54).
  For an `invited` account, the page links to the author terms (`/terms`)
  and says that signing in accepts them (D156).
- **FR-ACC-08**: Pressing "Sign in" with a valid link signs that browser in and
  marks an `invited` account `active`. An expired or used link shows an error
  with a "send a new link" action. A link of a `revoked` account doesn't work
  either, with the same error (D122).

## Session

- **FR-ACC-09**: The session is an HTTP-only, secure, same-site cookie,
  separate from the learner cookie. It lasts 30 days (D25) and is renewed on
  use, like the learner cookie (D141). The server stores only its hash.
- **FR-ACC-10**: The account can sign out, which ends the session.

## Invitations and roles

- **FR-ACC-11**: The admin invites an author by email (D25). This creates an
  `invited` account and sends an invitation email with a magic link valid for
  7 days (D53). The admin can resend it.
- **FR-ACC-12**: The admin sees all accounts with role, status and last
  sign-in.
- **FR-ACC-13**: The admin can revoke an author: the account becomes `revoked`,
  its sessions end and its unused links are deleted. Its exercises stay as
  they are; only the admin can manage them from then on (D55). The admin can
  reinstate a revoked author: the account becomes `active` again and manages
  its exercises again, signing in with a magic link as usual (D122). The
  admin can delete a revoked account that has no exercises, with its
  sessions and links (D128). Revoking an invited author cancels the
  invitation (D200).
- **FR-ACC-14**: There is exactly one admin (D56). The admin role can't be
  granted or revoked from the UI.

## First-install setup

- **FR-ACC-15**: Until setup is finished, every page except the setup URL
  shows "setup in progress" (D30). Setup is finished when an admin account
  exists (D127).
- **FR-ACC-16**: On every start while setup isn't finished, the server creates
  a new random secret of at least 128 bits in memory and logs the setup path
  containing it, e.g. `/setup/<secret>` (the public URL isn't known yet).
  Nothing is persisted; after a restart only the newest URL works (D57).
- **FR-ACC-17**: At the setup URL the operator enters the admin email. This
  creates the admin account as `active` and signs the admin in directly. No
  email is sent (D74).
- **FR-ACC-18**: Setup is then finished: the setup URL stops working and the
  admin lands on the settings panel, asked to set the public URL and
  configure email.
- **FR-ACC-19**: The settings panel has a "send test email" button that sends
  to the admin email. Until a test email succeeds and the public URL is set,
  inviting authors and signing in by magic link are disabled with a clear
  message (D74, D124). Success is stored in the settings, so it survives a
  restart; saving the SMTP settings clears it until a new test succeeds
  (D123).
- **FR-ACC-20**: Recovery: a command-line command (e.g.
  `speech-shadowing admin-login --data-dir <dir>`) creates a single-use admin
  sign-in link valid for 15 minutes and prints it to the terminal (D76). It
  works while the server is running. Its use is logged. The link behaves like
  a magic link (FR-ACC-07, 08). If the public URL isn't set, it prints only
  the path, `/auth/<token>` (D124).

## Email

- **FR-ACC-21**: If an email can't be sent, the person who asked for it sees an
  error and can retry. The failure is logged. A failed invitation keeps the
  `invited` account, so the admin can resend it (D129). The sign-in email is
  the exception: it is sent after the reply, and a failure is only logged
  (D172).
- **FR-ACC-22**: Emails follow the format and structure in 06.05 (D159).
