# 06.05 — Emails

Status: done

The app sends three emails (D159). This part fixes their format and
structure. The texts live in the message files (FR-I18N-08), in Italian and
English (FR-I18N-01); each is written in the task that sends the email and
approved in its pull request.

`admin-login` prints its link and sends no email (FR-ACC-20).

## Format

- Plain text only, UTF-8. No HTML, images or tracking. Formatted emails are a
  future expansion (appendix B).
- From: the fixed display name "Speech Shadowing" and the sender address from
  the settings (S14). No `Reply-To`.
- Header `Auto-Submitted: auto-generated`, so mailboxes don't send automatic
  replies (e.g. out of office) to the sender address.
- Language: the UI language of whoever asked for the email (FR-I18N-07). The
  test email uses the admin's current language.
- Links are absolute, built from the public URL (D124), each on a line of its
  own so mail apps make it clickable.
- Expiry times come from the parameters (appendix A), not from the text.
- Every email ends with a footer: the site name and the public URL.

## The emails

| Email | Sent by | Subject | Body, in order |
|-------|---------|---------|----------------|
| Test email | "Send test email" (FR-ACC-19) | Test email from Speech Shadowing | The email settings work. No link. |
| Sign-in link | The sign-in page (FR-ACC-03) or "send a new link" (FR-ACC-08) | Your sign-in link | The link. It works once, within the magic-link validity (D53). The page it opens has a "Sign in" button to press (D54). If you didn't ask for it, ignore this email: nothing changes. |
| Invitation | Invite or resend (FR-ACC-11) | You're invited to write exercises | You've been invited to write exercises on the site; who invited is not named (D159). The link, valid for the invitation validity (D53), with the same "Sign in" note. Link to the author terms (`/terms`): signing in accepts them (D156). If you didn't expect it, ignore this email. |

Subjects give the meaning; the exact wording is in the message files.
