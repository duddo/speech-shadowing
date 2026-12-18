# 04.05 — Learner identity (LRN)

Status: done

Covers journeys L1, L5, L6 (D8, D11, D22, D29, D42, D46).

## Creation and token

- **FR-LRN-01**: A visitor without a valid token can browse the home page
  (intro + catalogue) and open exercises. No cookie is set (D46).
- **FR-LRN-02**: Pressing "Start exercise" without a valid token creates a
  learner with a random nickname, issues the token and starts the exercise
  (D46).
- **FR-LRN-03**: The token is a random secret of at least 128 bits, kept in an
  HTTP-only, secure, same-site cookie. The server stores only a hash of it
  (D43).
- **FR-LRN-04**: The cookie lasts 12 months and is renewed on each visit.
- **FR-LRN-05**: An invalid or unknown token is treated as no token (FR-LRN-01):
  the cookie is cleared.
  No error is shown. A lost token means lost progress (D11).

## Nickname

- **FR-LRN-06**: Assigned nicknames are an adjective + an animal, from curated
  harmless lists, e.g. "BlueOtter" (D29). On collision a numeric suffix is
  added, e.g. "BlueOtter42" (D44). Adjective + animal is at most 16
  characters, so a suffix of up to 4 digits always fits in 20 (D146).
- **FR-LRN-07**: The learner can change their nickname at any time: 3–20
  characters; ASCII letters (A–Z, a–z), digits, spaces, `_` and `-` (D44,
  D135). Leading and trailing spaces are removed, and inner runs of spaces
  become one. The form says "Don't use your real name" (D155).
- **FR-LRN-08**: A new nickname is rejected if it contains a word from the
  English or Italian offensive-word lists (D29), as a whole word (D191).
  Matching ignores case and common letter swaps (e.g. "0" for "o").
- **FR-LRN-09**: Nicknames are unique, ignoring case (D44). A taken nickname
  is rejected with "already in use".

## Forget me

- **FR-LRN-10**: "Forget me" asks for confirmation on its own page (S7), not
  in a browser dialog, then deletes the learner and all their attempts (D22)
  and clears the cookie. The next visit starts as a new learner.

## Inactivity

- **FR-LRN-11**: A daily job deletes learners whose last activity is more than
  12 months old, as in FR-LRN-10 (D42). Activity = any authenticated request.
