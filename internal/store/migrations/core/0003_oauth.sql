ALTER TABLE providers ADD COLUMN kind TEXT NOT NULL DEFAULT 'smtp' CHECK (kind IN ('smtp', 'google', 'microsoft', 'proton', 'exchange'));
ALTER TABLE providers ADD COLUMN auth TEXT NOT NULL DEFAULT 'none' CHECK (auth IN ('none', 'password', 'oauth', 'oauth_app'));
UPDATE providers SET auth = 'password' WHERE username <> '';
ALTER TABLE providers ADD COLUMN client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN secret_sealed BLOB;
ALTER TABLE providers ADD COLUMN tenant TEXT NOT NULL DEFAULT '';
-- Only for a service that CMDsmtp doesn't know.
ALTER TABLE providers ADD COLUMN auth_url TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN token_url TEXT NOT NULL DEFAULT '';
ALTER TABLE providers ADD COLUMN scope TEXT NOT NULL DEFAULT '';

CREATE TABLE oauth_tokens (
  provider_id    INTEGER PRIMARY KEY REFERENCES providers (id) ON DELETE CASCADE,
  account        TEXT NOT NULL,
  refresh_sealed BLOB,
  access_sealed  BLOB,
  expires_at     INTEGER NOT NULL,
  renewed_at     INTEGER NOT NULL,
  error          TEXT NOT NULL DEFAULT ''
) STRICT;
