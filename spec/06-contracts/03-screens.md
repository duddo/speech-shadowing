# 06.03 — Screens

Status: done

What each screen shows and which states it has. Not a visual design. Every
text is translated (FR-I18N).

## Common layout

- **Header**: logo and app name (link to home, D196); "My progress" once a learner exists,
  shown as a medal icon and the learner's nickname (D195, D201); "My exercises" and "Sign out" for a signed-in
  account, plus "Admin" for the admin; "Sign in", for teachers, for anyone
  not signed in (D171, D180); the language switch (IT / EN); the theme switch,
  light or dark (D184). On a phone the links, the theme switch and the
  language switch fold into a menu (D180, D203).
- **Footer**: link to the About page (`/about`, D86); links to the GitHub
  repository and to totaro.net (D195); the running version, e.g. `v0.2.1`
  (D208).
- Mobile first: every screen works at phone width (about 400 px).
- Style (D179): one stylesheet of our own, the squared school notebook look,
  with the Atkinson Hyperlegible font served by the app. Templates use
  semantic HTML and only our own classes.
- Every page's title names the page first (WCAG 2.4.2).
- Learner screens say "sentences" for segments (D181).
- Colour is never the only signal: scores show the number, and word-diff marks
  also use underline or strike-through.

## Learner

### S1 — Home
- Short intro: what shadowing is and how the app works (2–3 lines).
- Search box; the list filters as the user types.
- Exercise list (FR-CAT-03): title, description, number of sentences (D181),
  exercise score if any (FR-CAT-04).
- States: list · no exercises yet · no matches.

### S2 — Exercise page
- Title, description, number of segments, voice (e.g. "British, female").
- "Start exercise" button (FR-PRA-00). For an author or the admin on a draft:
  a "Preview" label (D49).
- For a visitor without a learner, one line under Start: starting keeps
  their progress on this browser for 12 months, using a cookie; link to
  About (D151).

### S3 — Practice
Top: exercise title, position "3 / 8", previous and next.
Middle: reference text (always, D31); player with play/pause, waveform,
speed 1× / 0.75× (FR-PRA-04, 05); "Synthetic voice" for TTS audio (D154).
Bottom: the recording area, with these states:

| State | Shows | Actions |
|-------|-------|---------|
| Ready | "Listen, then record" | Record |
| Mic blocked | Short note: microphone is blocked, how to allow it in the browser's site settings, then reload (D137) | — |
| No microphone | "No microphone found" (D186) | Record |
| Recording | Elapsed time and the limit (D33) | Stop |
| Scoring | Spinner, "Scoring…" (FR-PRA-11) | — |
| Result | Score % in its colour; "Perfect" at 100 % (D37); the reference text with the word diff; the fix cards (D204); own recording player (FR-PRA-13) | Retry (a new take, D186) · Next |
| Too short / silent | "Too short, try again" (FR-PRA-09) | Record |
| Nothing recognised | "Nothing recognised, try again" (D38) | Record |
| Busy | "The server is busy, try again in a moment" (`503`) | Retry (same take, D144) · Record |
| Error | Short error message (FR-PRA-16) | Retry (same take, D144) · Record |

**Word diff** (FR-SCO-10, D87, D204): the reference text, word by word,
wrapping as needed, under the line "Under each mistake: what you said".
- Matched: the word alone.
- Wrong: under the word, what was heard, in a filled box; "different".
- Missed: under the word, "?" in a dashed box; "missing".
- Extra words heard: in their place, "+" with the word heard under it in an
  outlined box; "added".

Each mistake also has a number, the same as its card's. A mistake is never
shown by colour alone (NFR-ACC-03), and screen readers hear what it is.

**Fix cards** (D204): one per mistake, in the order of the text.

| Mistake | Title | Detail |
|---------|-------|--------|
| Wrong | Say "X" | You said "Y". |
| Missed | Don't skip "X" | It goes before "N". |
| Extra | No "X" before "N" | You said an extra word. |
| Extra, the same word as a neighbour | Say "X" only once | You said it multiple times. |
| The same, where the text itself repeats the word | Say "X X" | You said it multiple times. |

- N is the next word of the reference text. At the end of the text, it is
  the previous one, and "before" becomes "after".
- Words are quoted without the punctuation around them, in the exercise's
  language. "The same word" ignores case, accents, the kind of
  apostrophe and that punctuation.
- All the extra repeats of a word share one card and one number (D206).
- An extra word that is the same as a wrong word next to it shares its card
  and number: for "can" heard as "can can't", Say "can", You said "can can't"
  (D206).
- Missed words in a row share one card and one number: Don't skip "on Sunday".
- Wrong words for which something was heard only once (e.g. "1990" for
  "nineteen eighty", D185) share one card and one number. The card also quotes the words between
  them (D206).
- When N is the same word as the missed one, "It goes before N" is left out:
  the number shows the place.
- When what was heard has digits and the reference words have none, "You said"
  is left out of the card. The word diff still shows it.
- When the score shown is 0–33 % (red), there are no cards: "Listen again and
  retry". At 100 % there are none either.

### S4 — Summary
Each segment with its best score, or "not attempted" (FR-PRA-15). Exercise
score (FR-CAT-04). Actions: "Practise again", "Back to exercises". In preview
only stored scores appear, so preview attempts are not shown (D130).

### S5 — My progress
One page with the learner's own things (D195), in this order:
- Nickname with an edit form (FR-LRN-07…09) and the hint "Don't use your
  real name" (D155); errors: too short or long, invalid characters,
  offensive, already in use.
- List of exercises practised (FR-PRG-01), each with exercise score; expanding
shows each segment's text, best score and attempt count; expanding a segment
shows its attempts (date, score). Labels: "currently unavailable" (FR-PRG-05),
"no longer available" (FR-PRG-06). States: list · nothing practised yet.
- "Forget me" link.

### S6 — Profile
Merged into S5 (D195).

### S7 — Forget me
Explains what will be deleted. Actions: "Delete everything" · "Cancel".

## Accounts

### S8 — Sign in
Email field, "Send link". After sending: "If this email belongs to an account,
we've sent a link" (FR-ACC-03). Rate limit: "Too many requests, try later".
Either message comes with "Use a different email", which shows the form again;
the form itself is hidden.
When email isn't configured: "Sign-in by email is not available yet"
(FR-ACC-19).

### S9 — Sign-in link
"Sign in" button (FR-ACC-07). For an invitation: a link to the author terms
and "Signing in accepts them" (D156). Expired or used link: message and
"Send a new link".

## Authoring

### S10 — My exercises
Table: title, status, segments, last change. "New exercise", which opens a
form: title, description, voice (FR-AUT-04). The admin also sees the author
column (FR-AUT-01).

### S11 — Exercise editor (draft)
- Layout (D182): the segment list on the left, the fields on the right (under
  the list on a phone). If the voice has no server, one notice at the top.
- Fields: title, description, voice (FR-AUT-03, 10). Save.
- Segment list. Each segment shows: position, text, audio status, actions.

| Segment state | Shows | Actions |
|---------------|-------|---------|
| Generating | Spinner (D85); edits blocked (D115) | — |
| Ready (TTS) | Player | Edit text · Record my own · Move · Delete |
| Ready (author) | Player, "your recording" | Edit text · Re-record · Use TTS · Move · Delete |
| Failed | Error message | Retry · Edit text · Record my own · Delete |
| Recording own | Elapsed time, limit | Stop |
| Reviewing own | Player of the new take | Keep · Discard |
| Editing text | Text field; warning if an author recording will be lost (FR-AUT-14) | Save · Cancel |

- "Add segment": text field and Add, at the end of the list.
- Header actions: "Preview" (D49), "Publish" (with errors if FR-AUT-15
  isn't met), "Delete" (confirmation step in the page).

### S12 — Exercise view (published)
Read-only: fields and segments with players. Actions: "Unpublish to edit"
(confirmation step), "Preview".

## Admin

### S13 — Accounts
Table: email, role, status, last sign-in. Invite form (email). Per author:
"Resend invitation" (invited), "Revoke" (invited or active, with
confirmation, D200), "Reinstate" and "Delete" (revoked; Delete only without
exercises, with confirmation). The admin pages share one menu: "Accounts",
then the settings groups (D200).

### S14 — Settings
One form per group (D65), each with Save. The page shows one group at a
time, chosen from a menu (D183):
- **General**: public URL.
- **Email (SMTP)**: host, port, security (STARTTLS or TLS; default
  STARTTLS; no unencrypted option, D145), user, password, sender address
  (e.g. a no-reply address, D159); "Send test email". A banner on every
  admin page until the test succeeds and the public URL is set (FR-ACC-19).
- **Speech-to-text**: endpoint, model, API key (optional); a note that the
  endpoint must run on a server we control, never a cloud service (D153);
  "Test" with a WAV file (D173).
- **Voices**: for each of the four voices, endpoint + model + voice id + API
  key (optional) (D119), each voice folded to one line that says whether it
  has a server (D183); "Test" with a sample sentence; "Regenerate all TTS",
  with a confirmation step.
- Passwords and API keys are never sent back to the form; leaving the field
  empty keeps the stored value.
- **Parameters**: every appendix A parameter with its default shown, in six
  blocks (D183).

## Setup and system pages

- **S15 — Setup**: admin email field, "Create admin" (FR-ACC-17).
- **S16 — Setup in progress**: shown on every other page until setup is done.
- **S17 — Errors**: not found (404), not allowed (403), something went wrong
  (500). Each with a link home.
- **S18 — About** (D86, D91): privacy notes in two layers, a short version
  for children and the full notice (D157); contacts, including where to
  report content; a note about the author; and the accessibility goal
  (WCAG 2.1 AA, not audited, D97). Static content, in Italian and English,
  part of the app (D193).
- **S19 — Author terms** (D156): static page at `/terms`, in Italian and
  English, part of the app.
