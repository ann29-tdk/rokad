CREATE TABLE tallies (
  name TEXT PRIMARY KEY,
  times BIGINT NOT NULL,
  started_at BIGINT NOT NULL
);
CREATE INDEX tallies_started ON tallies (started_at);
