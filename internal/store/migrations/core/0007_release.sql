-- Names that a certificate is fetched for by itself, separated by spaces; empty for one that somebody pasted.
ALTER TABLE certificates ADD COLUMN acme_names TEXT NOT NULL DEFAULT '';
-- 0 while a self-signed one stands in.
ALTER TABLE certificates ADD COLUMN acme_issued INTEGER NOT NULL DEFAULT 0;
ALTER TABLE certificates ADD COLUMN acme_tried_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE certificates ADD COLUMN acme_problem TEXT NOT NULL DEFAULT '';

CREATE TABLE client_macs (
  -- As 00:1a:2b:3c:4d:5e.
  mac       TEXT PRIMARY KEY,
  client_id INTEGER NOT NULL REFERENCES clients (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX client_macs_client ON client_macs (client_id);

CREATE TABLE dkim_keys (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE, -- the domain
  selector   TEXT NOT NULL,
  enabled    INTEGER NOT NULL,
  public     TEXT NOT NULL, -- for the DNS record, in Base64
  key_sealed BLOB NOT NULL,
  updated_at INTEGER NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1
) STRICT;
