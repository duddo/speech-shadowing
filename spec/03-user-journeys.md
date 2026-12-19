# 03 — User journeys

Status: done

## Learner

### L1 — First visit
1. The visitor opens the home page, or a link to an exercise shared by a
   teacher. The home page shows a short intro and the catalogue. No cookie
   yet (D46).
2. The UI language comes from the browser: Italian if the browser is Italian,
   English otherwise. The switch is always visible (D4, D28).
3. They open an exercise and press "Start exercise". The app creates a learner
   with a random nickname and stores the token in a cookie (D8, D43, D46).
4. Practice begins (L3).

### L2 — Browse the catalogue
1. The learner sees the published exercises as a list (D27, D39): title,
   description, number of segments, and their own best score per exercise if
   any.
2. A simple search filters by title and description (D27).
3. They pick an exercise.

### L3 — Practise an exercise
1. The exercise page shows title, description and "Start exercise" (D46).
   Pressing it opens the first segment. The learner moves with previous
   and next (D24).
2. The learner listens to the reference audio, as many times as they like.
3. After listening, they record their repetition, then stop. "Repeat after"
   mode only (D23).
4. The app shows the score and the reference text, each word marked as
   matched, wrong (with what was heard) or missed, plus any extra words heard
   (D24, D106).
5. They retry, or move to the next segment.
6. After the last segment, a short summary shows the best score per segment.
   (D24)

### L4 — Check progress
1. The learner opens "My progress".
2. They see each exercise they practised, with the best score per segment and
   their attempt history. Deleted content is shown as "no longer available"
   (D21).

### L5 — Change nickname
The learner edits their nickname from My progress (D195). It is checked against
offensive-word lists in English and Italian (D29).

### L6 — Forget me
The learner selects "forget me" and confirms. The app deletes all their data
(D22) and the browser starts over as a new learner (L1).

## Author

### A1 — Sign in
1. The author enters their email.
2. They receive a magic link and open it (D12).
3. They are signed in. The browser session lasts 30 days (D25).

### A2 — Create an exercise
1. The author creates an exercise as a draft, with a title, a description and
   a voice (D47).
2. They add segments one by one. For each segment they type the reference text,
   and the server generates TTS audio (D14).
3. They listen to it. If they're not satisfied, they record their own version
   in the browser (D19).
4. They can reorder, edit or delete segments.
5. They can try it in practice mode first (preview, D49).
6. They publish the exercise (D16).

### A3 — Change a published exercise
The author unpublishes the exercise (back to draft), edits it, and publishes it
again (D18).

### A4 — Delete a draft
The author deletes a draft exercise and confirms (D21).

## Admin

### AD1 — Manage authors
1. The admin enters an email and grants the author role. The app sends an
   invitation with a magic link. Invitation is the only way to become an author
   (D25).
2. The admin can revoke the author role, and reinstate it later (D122).

### AD2 — Manage any exercise
The admin can do A2–A4 on any exercise (D20).

### AD3 — Bootstrap
1. On first start, the server logs a setup URL containing a random secret
   (D30). Until setup is finished, every other page is disabled.
2. The operator opens that URL and enters the admin email. They are signed in
   directly; no email is sent (D26, D74). The setup page is gone.
3. The admin sets the public URL, configures email (SMTP) in the settings
   panel and sends a test email. Until both are done, invitations and
   magic-link sign-in are disabled (D124).
4. From then on the admin signs in like an author (A1).
