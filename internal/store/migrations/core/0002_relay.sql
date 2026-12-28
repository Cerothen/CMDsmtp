CREATE TABLE certificates (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  cert_pem   TEXT NOT NULL,
  key_sealed BLOB NOT NULL,
  self_made  INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE listeners (
  id              INTEGER PRIMARY KEY,
  name            TEXT NOT NULL UNIQUE COLLATE NOCASE,
  enabled         INTEGER NOT NULL,
  bind            TEXT NOT NULL,
  tls_mode        TEXT NOT NULL CHECK (tls_mode IN ('none', 'starttls', 'starttls_required', 'implicit')),
  auth_mode       TEXT NOT NULL CHECK (auth_mode IN ('none', 'optional', 'required')),
  unknown_clients TEXT NOT NULL CHECK (unknown_clients IN ('refuse', 'hold')),
  certificate_id  INTEGER REFERENCES certificates (id),
  max_size_mb     INTEGER NOT NULL,
  max_recipients  INTEGER NOT NULL,
  max_connections INTEGER NOT NULL,
  timeout_seconds INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL,
  version         INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE providers (
  id              INTEGER PRIMARY KEY,
  name            TEXT NOT NULL UNIQUE COLLATE NOCASE,
  enabled         INTEGER NOT NULL,
  is_default      INTEGER NOT NULL,
  host            TEXT NOT NULL,
  port            INTEGER NOT NULL,
  tls_mode        TEXT NOT NULL CHECK (tls_mode IN ('none', 'starttls', 'implicit')),
  cert_sha256     TEXT NOT NULL,
  username        TEXT NOT NULL,
  password_sealed BLOB,
  max_connections INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL,
  version         INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE UNIQUE INDEX one_default_provider ON providers (is_default) WHERE is_default = 1;

CREATE TABLE clients (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE COLLATE NOCASE,
  state        TEXT NOT NULL CHECK (state IN ('pending', 'approved', 'denied')),
  username     TEXT UNIQUE COLLATE NOCASE,
  note         TEXT NOT NULL,
  last_seen_at INTEGER,
  updated_at   INTEGER NOT NULL,
  version      INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE client_networks (
  network   TEXT PRIMARY KEY,
  client_id INTEGER NOT NULL REFERENCES clients (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX client_networks_client ON client_networks (client_id);

CREATE TABLE client_passwords (
  id           INTEGER PRIMARY KEY,
  client_id    INTEGER NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  label        TEXT NOT NULL,
  hash         BLOB NOT NULL UNIQUE,
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER
) STRICT;
CREATE INDEX client_passwords_client ON client_passwords (client_id);
