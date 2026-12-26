CREATE TABLE users (
  id TEXT PRIMARY KEY,
  email TEXT,
  name TEXT NOT NULL,
  password TEXT NOT NULL,
  payday INTEGER NOT NULL DEFAULT 1 CHECK (payday BETWEEN 1 AND 28),
  theme TEXT NOT NULL DEFAULT 'system',
  sample BOOLEAN NOT NULL DEFAULT FALSE,
  created_at BIGINT NOT NULL,
  expires_at BIGINT
);
CREATE UNIQUE INDEX users_email ON users (email);

CREATE TABLE sessions (
  digest TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at BIGINT NOT NULL,
  seen_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE tickets (
  digest TEXT PRIMARY KEY,
  purpose TEXT NOT NULL,
  email TEXT NOT NULL,
  name TEXT NOT NULL,
  password TEXT NOT NULL,
  code TEXT NOT NULL,
  live BOOLEAN NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  sends INTEGER NOT NULL DEFAULT 1,
  created_at BIGINT NOT NULL,
  sent_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL
);
CREATE INDEX tickets_email ON tickets (email, sent_at);

CREATE TABLE slips (
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  month TEXT NOT NULL,
  once BOOLEAN NOT NULL,
  gross BIGINT NOT NULL CHECK (gross >= 0),
  pf BIGINT NOT NULL CHECK (pf >= 0),
  tax BIGINT NOT NULL CHECK (tax >= 0),
  tax_feb BIGINT NOT NULL CHECK (tax_feb >= 0),
  other BIGINT NOT NULL CHECK (other >= 0),
  employer_pf BIGINT NOT NULL CHECK (employer_pf >= 0),
  PRIMARY KEY (user_id, month, once)
);

CREATE TABLE categories (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 8),
  cap BIGINT NOT NULL DEFAULT 0 CHECK (cap >= 0),
  archived BOOLEAN NOT NULL DEFAULT FALSE,
  created_at BIGINT NOT NULL
);
CREATE UNIQUE INDEX categories_slot ON categories (user_id, slot) WHERE archived = FALSE;
CREATE UNIQUE INDEX categories_name ON categories (user_id, lower(name)) WHERE archived = FALSE;

CREATE TABLE goals (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  target BIGINT NOT NULL CHECK (target > 0),
  opening BIGINT NOT NULL DEFAULT 0 CHECK (opening >= 0),
  by_month TEXT,
  closed BOOLEAN NOT NULL DEFAULT FALSE,
  created_at BIGINT NOT NULL
);
CREATE INDEX goals_user ON goals (user_id);

CREATE TABLE bills (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  amount BIGINT NOT NULL CHECK (amount > 0),
  day INTEGER NOT NULL CHECK (day BETWEEN 1 AND 31),
  category_id TEXT REFERENCES categories (id) ON DELETE SET NULL,
  goal_id TEXT REFERENCES goals (id) ON DELETE SET NULL,
  paid_by TEXT NOT NULL,
  auto BOOLEAN NOT NULL DEFAULT FALSE,
  from_month TEXT NOT NULL,
  until_month TEXT,
  created_at BIGINT NOT NULL
);
CREATE INDEX bills_user ON bills (user_id);

CREATE TABLE entries (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('spend', 'income', 'save', 'withdraw')),
  amount BIGINT NOT NULL CHECK (amount > 0),
  date TEXT NOT NULL,
  note TEXT NOT NULL,
  category_id TEXT REFERENCES categories (id) ON DELETE SET NULL,
  goal_id TEXT REFERENCES goals (id) ON DELETE SET NULL,
  bill_id TEXT REFERENCES bills (id) ON DELETE SET NULL,
  bill_month TEXT,
  paid_by TEXT NOT NULL,
  request_key TEXT,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL,
  deleted_at BIGINT
);
CREATE INDEX entries_order ON entries (user_id, date, created_at, id);
CREATE INDEX entries_goal ON entries (goal_id);
CREATE UNIQUE INDEX entries_request ON entries (user_id, request_key);

CREATE TABLE marks (
  bill_id TEXT NOT NULL REFERENCES bills (id) ON DELETE CASCADE,
  month TEXT NOT NULL,
  paid BOOLEAN NOT NULL,
  entry_id TEXT REFERENCES entries (id) ON DELETE SET NULL,
  PRIMARY KEY (bill_id, month)
);
CREATE INDEX marks_entry ON marks (entry_id);
