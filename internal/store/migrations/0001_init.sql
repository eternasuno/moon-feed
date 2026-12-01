CREATE TABLE feeds (
  id            TEXT    PRIMARY KEY,
  name          TEXT    NOT NULL,
  channel_json  TEXT    NOT NULL,
  options_json  TEXT    NOT NULL,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_sources (
  id          TEXT    PRIMARY KEY,
  feed_id     TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  kind        TEXT    NOT NULL,
  value       TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_processors (
  id          TEXT    PRIMARY KEY,
  feed_id     TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  code        TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_state (
  id               TEXT    PRIMARY KEY,
  feed_id          TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  next_fetch_at    INTEGER NOT NULL,
  last_fetch_at    INTEGER,
  last_success_at  INTEGER,
  last_error       TEXT
) STRICT;
CREATE INDEX feed_state_due ON feed_state(next_fetch_at);

CREATE TABLE tracked_items (
  id         TEXT    PRIMARY KEY,
  feed_id    TEXT    NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
  dedup_key  TEXT    NOT NULL,
  position   INTEGER NOT NULL,
  UNIQUE (feed_id, dedup_key)
) STRICT;
CREATE INDEX tracked_items_order ON tracked_items(feed_id, position);

CREATE TABLE jobs (
  id               TEXT    PRIMARY KEY,
  tracked_item_id  TEXT    NOT NULL UNIQUE REFERENCES tracked_items(id) ON DELETE CASCADE,
  input_json       TEXT    NOT NULL,
  claimed_at       INTEGER,
  created_at       INTEGER NOT NULL
) STRICT;
CREATE INDEX jobs_unclaimed ON jobs(id) WHERE claimed_at IS NULL;

CREATE TABLE output_items (
  id               TEXT    PRIMARY KEY,
  tracked_item_id  TEXT    NOT NULL UNIQUE REFERENCES tracked_items(id) ON DELETE CASCADE,
  status           TEXT    NOT NULL,
  item_json        TEXT    NOT NULL,
  error            TEXT,
  created_at       INTEGER NOT NULL,
  updated_at       INTEGER NOT NULL
) STRICT;

CREATE TABLE settings (
  id          TEXT    PRIMARY KEY,
  value_json  TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;
