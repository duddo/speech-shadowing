# ADR 006 — Magic link usable from any browser

Date: 2026-11-30 · Status: accepted · Decision: D54

## Context

Authors and the admin sign in with an emailed magic link, no passwords (D12).
Teachers may request the link on a PC and read email on a phone. School and
work mailboxes (e.g. Microsoft 365 Safe Links) often open every link
automatically to scan it.

## Options

- **A — Any browser**: the link carries a random token; whoever opens it and
  confirms is signed in, on that device. Simplest. Anyone who gets the email
  (forwarded, shared mailbox) can sign in.
- **B — Same browser only**: requesting the link also sets a short-lived
  cookie; the link works only in the browser that has it. A leaked email is
  useless. No cross-device sign-in; an extra cookie and an error page for
  "opened on another device".
- **C — Approve from the email**: the requesting page waits (polling); opening
  the link on any device approves it and signs in the waiting browser.
  Leaked email is useless and cross-device works. The most code (pending
  state, polling endpoint, timeout, fallback when the tab is closed). New
  risk: an attacker requests a link with the victim's email, and the victim
  approves it without thinking; needs a matching code shown on both sides.

## Decision

Option A. Opening the link shows a page with a "Sign in" button; only
pressing it uses the link.

## Consequences

- The "Sign in" button is required, for every option: mailbox scanners load
  the page but don't press buttons, so they don't use up the single-use link.
- A leaked email can be used for 15 minutes (D53), once. Accepted for v1
  with a handful of trusted authors.
- B and C are listed as future expansions.
