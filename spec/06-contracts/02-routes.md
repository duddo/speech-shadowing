# 06.02 — Routes

Status: done

Server-rendered HTML with htmx (D58, ADR 004). Like the schema, this is a v1
baseline (D82).

## Conventions (D83)

- **Pages and fragments**: a `GET` returns a full page. When htmx makes the
  request (header `HX-Request: true`), the same URL returns only the part of
  the page that changes. Every page also works without htmx.
- **Methods**: only `GET` and `POST`, with the action in the path (e.g.
  `POST /author/exercises/12/publish`). Plain HTML forms only support these
  two, so every action works without JavaScript.
- **After a POST**: either a fragment (htmx) or a `303` redirect to a page.
- **CSRF**: cookies are `SameSite=Lax`, and every `POST` is rejected unless
  its `Origin` header (or `Sec-Fetch-Site`) matches the site: the `Origin`
  host must equal the request's `Host` (D124), so the check works before the
  public URL is set. No CSRF tokens.
- **Cookies**: `learner` (learner token, D43), `session` (account session,
  FR-ACC-09), `lang` (UI language, D45).
- **Errors**: `400` invalid input (the form is shown again with messages),
  `403` not allowed, `404` not found or not visible, `409` segment busy
  (its audio is generating, D115), `422` recording not
  usable (too short, silent, nothing recognised; D38, D132), `429`
  rate-limited (FR-ACC-05), `503` busy (e.g. the transcription queue timed
  out, D73). Error pages and fragments are
  translated.
- **htmx and errors (D138)**: by default htmx doesn't show replies with an
  error status. It must be configured (`responseHandling`) to swap the
  fragments of `400`, `422`, `429` and `503`, or the learner is stuck on
  "Scoring…" and forms never show their errors.
- **Setup mode**: until setup is finished, every route except the setup URL,
  static files, `/robots.txt` and `/health` returns the "setup in progress"
  page (FR-ACC-15, D143, D198).
- In the tables: **L** = needs a learner cookie (without one: a page
  redirects to `/`, an action gets `403`, D192), **A** = needs an author or
  admin session, **AD** = admin only, **—** = public. **L/A**: a learner; on a
  draft, also the author or admin session (preview, D49, D130). Preview
  attempts are scored but not stored.

## Learner and public

| Method | Path | Who | Returns |
|--------|------|-----|---------|
| GET | `/` | — | Home: intro + catalogue (FR-CAT). `?q=` filters; htmx sends it as the user types. |
| GET | `/exercises/{id}` | — | Exercise page: title, description, "Start exercise" (FR-PRA-00). Drafts: only for their author and the admin (preview, D49). |
| POST | `/exercises/{id}/start` | — | Creates the learner and sets the `learner` cookie if missing (FR-LRN-02). Redirects to segment 1. Drafts: only for their author and the admin (D130). |
| GET | `/exercises/{id}/segments/{n}` | L/A | Practice view of segment at position `n` (FR-PRA, D84). Without a learner: redirect to the exercise page. |
| POST | `/exercises/{id}/segments/{n}/attempts` | L/A | Multipart upload, field `audio`. Returns the result fragment: score and word diff (FR-SCO, D106). `422` if too short or silent (FR-PRA-09, D132) or nothing recognised (D38). |
| GET | `/exercises/{id}/summary` | L/A | Summary: best score per segment (FR-PRA-15). |
| GET | `/progress` | — | Old address of My progress: `301` to `/me` (D195). |
| GET | `/me` | L | My progress (FR-PRG): nickname, progress, "forget me" (D195). Expand and collapse with `<details>`, no extra requests. |
| POST | `/me/nickname` | L | Change nickname (FR-LRN). Returns the nickname fragment, or errors. |
| GET | `/me/forget` | L | Confirmation page for "forget me". |
| POST | `/me/forget` | L | Deletes the learner (FR-LRN-10), clears the cookie, redirects to `/`. |
| POST | `/lang` | — | Fields `lang` = `it` or `en`, and `return` = the current path (D99). Sets the `lang` cookie, redirects to `return` (only same-site paths are accepted). |
| POST | `/theme` | — | Fields `theme` = `light` or `dark`, and `return` = the current path. Sets the `theme` cookie, redirects to `return`, as `/lang` does (D184). |
| GET | `/about` | — | About page: privacy notes, contacts, author (D86, D157). |
| GET | `/terms` | — | Author terms (D156). |
| GET | `/audio/{file}` | — | Reference audio (MP3). Cached forever: file names change when audio changes. |
| GET | `/static/{path}` | — | CSS, JavaScript, images, embedded in the executable. Pages link them as `?v=<hash of the content>`: that URL is cached for a year, any other is revalidated with its ETag (D197). |
| GET | `/robots.txt` | — | What crawlers may index; no AI training (D198). Also before setup. |
| GET | `/health` | — | `200 OK` when the app and the database work. For monitoring. |

## Sign-in

| Method | Path | Who | Returns |
|--------|------|-----|---------|
| GET | `/sign-in` | — | Email form (FR-ACC-03). |
| POST | `/sign-in` | — | Sends the link if the account exists. Always the same reply (FR-ACC-03). `429` when rate-limited. |
| GET | `/auth/{token}` | — | Page with the "Sign in" button (FR-ACC-07). Doesn't use the token. |
| POST | `/auth/{token}` | — | Uses the token, sets the `session` cookie, redirects to `/author`. |
| POST | `/sign-out` | A | Ends the session, redirects to `/`. |

## Authoring

`{id}` = exercise, `{sid}` = segment. An author can act only on their own
exercises; the admin on all (D20). Edits are refused on published exercises
(D18).

| Method | Path | Returns |
|--------|------|---------|
| GET | `/author` | My exercises (FR-AUT-01). |
| GET | `/author/exercises/new` | New exercise form: title, description, voice (FR-AUT-04, D120). |
| POST | `/author/exercises` | Creates a draft from the form, redirects to its edit page. |
| GET | `/author/exercises/{id}` | Edit page (draft) or read-only view with "Unpublish to edit" (published). |
| POST | `/author/exercises/{id}` | Updates title, description, voice. |
| POST | `/author/exercises/{id}/publish` | Publishes (checks FR-AUT-15). |
| POST | `/author/exercises/{id}/unpublish` | Back to draft. |
| POST | `/author/exercises/{id}/delete` | Deletes a draft (FR-AUT-16). Confirmation is a step in the page. |
| POST | `/author/exercises/{id}/segments` | Adds a segment; TTS is queued. Returns the segment fragment. |
| POST | `/author/exercises/{id}/segments/{sid}` | Updates the text (FR-AUT-14 warning shown before). |
| POST | `/author/exercises/{id}/segments/{sid}/move` | Field `dir` = `up` or `down`. Returns the segment list. |
| POST | `/author/exercises/{id}/segments/{sid}/delete` | Deletes the segment. |
| POST | `/author/exercises/{id}/segments/{sid}/recording` | Multipart, field `audio`: the author's recording (FR-AUT-11). |
| POST | `/author/exercises/{id}/segments/{sid}/use-tts` | Back to TTS audio (FR-AUT-12). |
| POST | `/author/exercises/{id}/segments/{sid}/retry-tts` | Re-queues a failed TTS job (FR-AUT-08). |
| GET | `/author/exercises/{id}/segments/{sid}/status` | Segment fragment. While audio is `pending`, htmx asks again every 2 s; the response stops this when the audio is ready or failed (D85). |

## Admin

| Method | Path | Returns |
|--------|------|---------|
| GET | `/admin/accounts` | Accounts list (FR-ACC-12). |
| POST | `/admin/accounts` | Invites an author by email (FR-ACC-11). |
| POST | `/admin/accounts/{aid}/resend` | Resends the invitation. |
| POST | `/admin/accounts/{aid}/revoke` | Revokes an author (FR-ACC-13). |
| POST | `/admin/accounts/{aid}/reinstate` | Reinstates a revoked author (FR-ACC-13). |
| POST | `/admin/accounts/{aid}/delete` | Deletes a revoked author with no exercises (FR-ACC-13, D128). Confirmation is a step in the page. |
| GET | `/admin/settings` | Settings panel: public URL, SMTP, STT, TTS voices, parameters (D65). `?group=` picks the group shown: `general` (default), `smtp`, `stt`, `tts`, `parameters` (D183). |
| POST | `/admin/settings/{group}` | Saves one group: `general`, `smtp`, `stt`, `tts`, `parameters`. |
| POST | `/admin/settings/smtp/test` | Sends a test email to the admin (FR-ACC-19). |
| POST | `/admin/settings/stt/test` | Multipart `audio`, a WAV file (D173): returns the transcript. |
| POST | `/admin/settings/tts/test` | Fields `voice`, `text`: returns an audio player fragment, its audio as a `data:` URL (D174). |
| POST | `/admin/settings/tts/regenerate-all` | Queues TTS for every segment without an author recording (D64). Published segments keep their audio until the new one is ready (D114). |

## Setup

| Method | Path | Returns |
|--------|------|---------|
| GET | `/setup/{secret}` | Admin email form (FR-ACC-17). Wrong secret: `404`. |
| POST | `/setup/{secret}` | Creates the admin, signs them in, redirects to `/admin/settings`. |
