CREATE TABLE channels (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  kind       TEXT NOT NULL,
  enabled    INTEGER NOT NULL,
  -- The address of a web service or a bot's token: whoever has it can post there.
  secret     BLOB,
  -- Whom the service tells: an email address or a chat. sender is for email only.
  target     TEXT NOT NULL,
  sender     TEXT NOT NULL,
  -- Codes of events, as a JSON list.
  events     TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1
) STRICT;

-- Empty: the superuser. Others came through an identity service, which gave them this role.
ALTER TABLE sessions ADD COLUMN role TEXT NOT NULL DEFAULT '';

CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE COLLATE NOCASE,
  hash         BLOB NOT NULL UNIQUE,
  -- What it may do and from where, separated by spaces. No network: from everywhere.
  scopes       TEXT NOT NULL,
  networks     TEXT NOT NULL,
  created_by   TEXT NOT NULL,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER,
  last_used_at INTEGER
) STRICT;
