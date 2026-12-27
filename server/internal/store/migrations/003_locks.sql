ALTER TABLE users ADD COLUMN secret TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN secret_step BIGINT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN notices BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE sessions ADD COLUMN id TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN device TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN place TEXT NOT NULL DEFAULT '';
UPDATE sessions SET id = substr(digest, 1, 26);
CREATE UNIQUE INDEX sessions_id ON sessions (id) WHERE id <> '';

ALTER TABLE tickets ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN secret TEXT NOT NULL DEFAULT '';
CREATE INDEX tickets_user ON tickets (user_id);

CREATE TABLE spares (
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  digest TEXT NOT NULL,
  PRIMARY KEY (user_id, digest)
);

CREATE TABLE passkeys (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  credential TEXT NOT NULL,
  public_key TEXT NOT NULL,
  counter BIGINT NOT NULL,
  synced BOOLEAN NOT NULL,
  name TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  used_at BIGINT
);
CREATE UNIQUE INDEX passkeys_credential ON passkeys (credential);
CREATE INDEX passkeys_user ON passkeys (user_id);

CREATE TABLE scans (
  digest TEXT PRIMARY KEY,
  code TEXT NOT NULL,
  state TEXT NOT NULL,
  device TEXT NOT NULL,
  place TEXT NOT NULL,
  number INTEGER NOT NULL,
  choices TEXT NOT NULL,
  user_id TEXT REFERENCES users (id) ON DELETE CASCADE,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL
);
CREATE UNIQUE INDEX scans_code ON scans (code);
CREATE INDEX scans_user ON scans (user_id);

CREATE TABLE letters (
  id TEXT PRIMARY KEY,
  address TEXT NOT NULL,
  subject TEXT NOT NULL,
  plain TEXT NOT NULL,
  html TEXT NOT NULL,
  tries INTEGER NOT NULL DEFAULT 0,
  next_at BIGINT NOT NULL,
  created_at BIGINT NOT NULL
);
CREATE INDEX letters_next ON letters (next_at);
