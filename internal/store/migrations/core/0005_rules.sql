ALTER TABLE listeners ADD COLUMN tag TEXT NOT NULL DEFAULT '';
-- Addresses the provider accepts as sender, separated by spaces. *@example.com stands for a whole domain.
ALTER TABLE providers ADD COLUMN senders TEXT NOT NULL DEFAULT '';

CREATE TABLE routing_rules (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE COLLATE NOCASE,
  enabled     INTEGER NOT NULL,
  position    INTEGER NOT NULL,
  conditions  TEXT NOT NULL,
  destination TEXT NOT NULL CHECK (destination IN ('default', 'provider', 'group', 'capture')),
  provider_id INTEGER REFERENCES providers (id),
  group_id    INTEGER REFERENCES failover_groups (id),
  -- What happens when a provider got a mail without answering.
  uncertain   TEXT NOT NULL CHECK (uncertain IN ('fallback', 'same', 'never')),
  updated_at  INTEGER NOT NULL,
  version     INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE transform_rules (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  enabled    INTEGER NOT NULL,
  position   INTEGER NOT NULL,
  conditions TEXT NOT NULL,
  actions    TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1
) STRICT;

-- The routing rules say this now. Without one, only the same provider gets such a mail again.
ALTER TABLE failover_groups DROP COLUMN uncertain;
