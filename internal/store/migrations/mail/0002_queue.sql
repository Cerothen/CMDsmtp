-- Names are copied, so that the history still reads right after something was deleted.
CREATE TABLE messages (
  id            INTEGER PRIMARY KEY,
  received_at   INTEGER NOT NULL,
  listener_name TEXT NOT NULL,
  client_id     INTEGER,
  client_name   TEXT NOT NULL,
  client_ip     TEXT NOT NULL,
  auth          TEXT NOT NULL,
  helo          TEXT NOT NULL,
  mail_from     TEXT NOT NULL,
  header_from   TEXT NOT NULL,
  subject       TEXT NOT NULL,
  message_id    TEXT NOT NULL,
  size          INTEGER NOT NULL,
  utf8          INTEGER NOT NULL,
  -- Header lines that the relay puts before the original.
  added         TEXT NOT NULL,
  has_secrets   INTEGER NOT NULL
) STRICT;
CREATE INDEX messages_received ON messages (received_at);

CREATE TABLE bodies (
  message_id INTEGER PRIMARY KEY REFERENCES messages (id) ON DELETE CASCADE,
  original   BLOB NOT NULL
) STRICT;

CREATE TABLE deliveries (
  id            INTEGER PRIMARY KEY,
  message_id    INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
  provider_id   INTEGER,
  provider_name TEXT NOT NULL,
  state         TEXT NOT NULL CHECK (state IN ('held', 'queued', 'sending', 'deferred', 'sent', 'failed', 'dead-letter', 'captured')),
  attempts      INTEGER NOT NULL DEFAULT 0,
  -- Attempts since the queue took it or somebody asked for another try.
  tries         INTEGER NOT NULL DEFAULT 0,
  give_up_at    INTEGER NOT NULL,
  next_at       INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL,
  reply         TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX deliveries_message ON deliveries (message_id);
CREATE INDEX deliveries_due ON deliveries (state, next_at);
CREATE INDEX deliveries_updated ON deliveries (state, updated_at);

CREATE TABLE delivery_recipients (
  delivery_id INTEGER NOT NULL REFERENCES deliveries (id) ON DELETE CASCADE,
  address     TEXT NOT NULL,
  state       TEXT NOT NULL CHECK (state IN ('open', 'sent', 'failed')),
  reply       TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (delivery_id, address)
) STRICT, WITHOUT ROWID;

CREATE TABLE attempts (
  id            INTEGER PRIMARY KEY,
  delivery_id   INTEGER NOT NULL REFERENCES deliveries (id) ON DELETE CASCADE,
  at            INTEGER NOT NULL,
  duration_ms   INTEGER NOT NULL,
  provider_name TEXT NOT NULL,
  outcome       TEXT NOT NULL CHECK (outcome IN ('sent', 'deferred', 'failed', 'uncertain')),
  reply         TEXT NOT NULL,
  tls           TEXT NOT NULL
) STRICT;
CREATE INDEX attempts_delivery ON attempts (delivery_id);
