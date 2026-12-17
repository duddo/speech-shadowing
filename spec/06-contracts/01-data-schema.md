# 06.01 — Data schema

Status: done

SQLite (D71).

**Status of this SQL (D82)**: it is the v1 baseline. The implementer copies it
as the first migration. After that, the migrations in the code are the source
of truth, and this file is not updated. Binding: tables, columns, constraints
and delete behaviour. Free for the implementer: indexes, exact syntax, and how
migrations are split into files.

## Conventions (D78)

- IDs: `INTEGER PRIMARY KEY` (SQLite rowid). Exercise IDs appear in shared
  links, e.g. `/exercises/12`.
- Timestamps: `INTEGER`, Unix seconds, UTC.
- Secrets (learner tokens, sessions, sign-in links) are stored only as SHA-256
  hashes.
- Text comparisons for nicknames and emails ignore case (`COLLATE NOCASE`).
- Foreign keys are enforced (`PRAGMA foreign_keys = ON`).
- Migrations: numbered SQL files embedded in the executable, applied at start;
  the current version is kept in `PRAGMA user_version`.

## Tables

```sql
-- Admin settings panel (D65): engines, SMTP, public URL, appendix A parameters.
-- A missing key means "use the default".
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL            -- JSON
);

CREATE TABLE accounts (
  id               INTEGER PRIMARY KEY,
  email            TEXT NOT NULL UNIQUE COLLATE NOCASE,
  role             TEXT NOT NULL CHECK (role IN ('author','admin')),
  status           TEXT NOT NULL CHECK (status IN ('invited','active','revoked')),
  created_at       INTEGER NOT NULL,
  last_sign_in_at  INTEGER
);

CREATE TABLE account_sessions (
  token_hash  BLOB PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  created_at  INTEGER NOT NULL,
  expires_at  INTEGER NOT NULL
);

-- Magic links, invitations and recovery links (FR-ACC-04, 11, 20).
CREATE TABLE sign_in_links (
  token_hash  BLOB PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  purpose     TEXT NOT NULL CHECK (purpose IN ('sign_in','invitation','recovery')),
  created_at  INTEGER NOT NULL,
  expires_at  INTEGER NOT NULL,
  used_at     INTEGER
);

CREATE TABLE learners (
  id              INTEGER PRIMARY KEY,
  nickname        TEXT NOT NULL UNIQUE COLLATE NOCASE,
  token_hash      BLOB NOT NULL UNIQUE,
  created_at      INTEGER NOT NULL,
  last_active_at  INTEGER NOT NULL
);

CREATE TABLE exercises (
  id            INTEGER PRIMARY KEY,
  author_id     INTEGER NOT NULL REFERENCES accounts(id),
  title         TEXT NOT NULL,
  description   TEXT NOT NULL DEFAULT '',
  language      TEXT NOT NULL DEFAULT 'en',  -- a code, not a table (D81)
  voice         TEXT NOT NULL CHECK (voice IN ('en-GB-f','en-GB-m','en-US-f','en-US-m')),
  status        TEXT NOT NULL CHECK (status IN ('draft','published')),
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL,
  published_at  INTEGER                      -- last publish; catalogue order (FR-CAT-01, D142)
);

CREATE TABLE segments (
  id            INTEGER PRIMARY KEY,
  exercise_id   INTEGER NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
  position      INTEGER NOT NULL,            -- 1..n, order in the exercise
  text          TEXT NOT NULL,
  audio_source  TEXT NOT NULL CHECK (audio_source IN ('tts','author')),
  audio_status  TEXT NOT NULL CHECK (audio_status IN ('pending','ready','failed')),
  audio_file    TEXT,                        -- file name under <data>/audio/
  audio_ms      INTEGER,                     -- duration, for the recording limit (D33)
  audio_error   TEXT,                        -- last TTS error, shown to the admin (D190)
  audio_retries INTEGER NOT NULL DEFAULT 0,  -- automatic TTS retries so far (D94)
  UNIQUE (exercise_id, position)
);

CREATE TABLE attempts (
  id              INTEGER PRIMARY KEY,
  learner_id      INTEGER NOT NULL REFERENCES learners(id) ON DELETE CASCADE,
  exercise_id     INTEGER REFERENCES exercises(id) ON DELETE SET NULL,
  segment_id      INTEGER REFERENCES segments(id) ON DELETE SET NULL,
  exercise_title  TEXT NOT NULL,             -- snapshot, shown if deleted (D21)
  segment_text    TEXT NOT NULL,             -- snapshot, shown if deleted (D21)
  score           REAL NOT NULL CHECK (score BETWEEN 0 AND 1),
  created_at      INTEGER NOT NULL
);
CREATE INDEX attempts_by_learner ON attempts (learner_id, exercise_id, segment_id);
```

## Notes

- **Deleted content (D21, D77)**: deleting an exercise or segment sets the
  attempt's reference to NULL; the snapshot columns keep a title and text to
  show next to "no longer available". History groups deleted content by these
  copies (D111).
- **TTS queue (D79)**: no jobs table. The background worker picks segments
  with `audio_status = 'pending'`. This survives restarts.
- **Regenerating published audio (D114)**: a segment of a published exercise
  keeps its `audio_file` while `pending`, and learners keep hearing it. The
  new file replaces it when ready. If the job fails, the segment goes back to
  `ready` with its old file, and the failure is logged.
- **Segment deleted during a job**: the worker drops the result.
- **Rate limits (FR-ACC-05, D80)**: kept in memory, not in the database; they
  reset on restart.
- **Not stored**: recordings (D3), transcripts (D15), preview attempts (D49),
  the setup secret (D57), UI language preference of learners (a cookie,
  D45).

## Files on disk

```
<data-dir>/
  speech-shadowing.db    SQLite database (+ -wal, -shm files)
  audio/                 reference audio, MP3 (D72)
    <random>.mp3         a new random name each time audio changes,
                         so browsers never play a stale cached file;
                         files no segment refers to are deleted by
                         the daily cleanup (D113)
  tmp/                   learner recordings and intermediate files,
                         deleted after use (D3); emptied at start
```
