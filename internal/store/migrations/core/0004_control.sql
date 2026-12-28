CREATE TABLE failover_groups (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE COLLATE NOCASE,
  is_default   INTEGER NOT NULL,
  -- Temporary refusals of a mail by one provider before the next one gets it.
  switch_after INTEGER NOT NULL,
  -- Whether the next provider may try what one refuses for reasons of policy or quota.
  on_policy    INTEGER NOT NULL,
  -- The provider got the mail but didn't answer. fallback: once more, then the next. same: only this provider. never: give up.
  uncertain    TEXT NOT NULL CHECK (uncertain IN ('fallback', 'same', 'never')),
  updated_at   INTEGER NOT NULL,
  version      INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE UNIQUE INDEX one_default_group ON failover_groups (is_default) WHERE is_default = 1;

CREATE TABLE failover_members (
  group_id    INTEGER NOT NULL REFERENCES failover_groups (id) ON DELETE CASCADE,
  provider_id INTEGER NOT NULL REFERENCES providers (id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  PRIMARY KEY (group_id, provider_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX failover_members_provider ON failover_members (provider_id);

CREATE TABLE suppressions (
  id         INTEGER PRIMARY KEY,
  -- In small letters. @example.com stands for everybody there.
  address    TEXT NOT NULL UNIQUE,
  reason     TEXT NOT NULL,
  source     TEXT NOT NULL CHECK (source IN ('auto', 'manual')),
  created_at INTEGER NOT NULL,
  expires_at INTEGER
) STRICT;

ALTER TABLE clients ADD COLUMN capture INTEGER NOT NULL DEFAULT 0;
-- Recipients in that time; 0 is no limit.
ALTER TABLE clients ADD COLUMN per_minute INTEGER NOT NULL DEFAULT 0;
ALTER TABLE clients ADD COLUMN per_hour INTEGER NOT NULL DEFAULT 0;
ALTER TABLE clients ADD COLUMN per_day INTEGER NOT NULL DEFAULT 0;
CREATE TABLE client_certificates (
  -- SHA-256, in hex.
  fingerprint TEXT PRIMARY KEY,
  client_id   INTEGER NOT NULL REFERENCES clients (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX client_certificates_client ON client_certificates (client_id);

ALTER TABLE listeners ADD COLUMN client_certs TEXT NOT NULL DEFAULT 'none' CHECK (client_certs IN ('none', 'optional', 'required'));
ALTER TABLE listeners ADD COLUMN trusted_proxies TEXT NOT NULL DEFAULT '';

ALTER TABLE providers ADD COLUMN certificate_id INTEGER REFERENCES certificates (id);
-- Mails in that time; 0 is no limit.
ALTER TABLE providers ADD COLUMN per_minute INTEGER NOT NULL DEFAULT 0;
ALTER TABLE providers ADD COLUMN per_day INTEGER NOT NULL DEFAULT 0;
