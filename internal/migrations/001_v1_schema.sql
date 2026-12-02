-- The v1 schema, copied from spec 06.01 (D82).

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
  audio_error   TEXT,                        -- last TTS error, shown to the author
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
