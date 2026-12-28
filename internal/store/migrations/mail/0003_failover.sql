ALTER TABLE deliveries ADD COLUMN group_id INTEGER;
-- Temporary refusals by the provider that has the mail now.
ALTER TABLE deliveries ADD COLUMN tries_here INTEGER NOT NULL DEFAULT 0;
-- How often a provider got the mail without answering.
ALTER TABLE deliveries ADD COLUMN uncertain INTEGER NOT NULL DEFAULT 0;
-- Only provider_id may have it, since that one may have sent it already.
ALTER TABLE deliveries ADD COLUMN stay INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN recipients INTEGER NOT NULL DEFAULT 1;
CREATE INDEX messages_client ON messages (client_id, received_at);
CREATE INDEX attempts_provider ON attempts (provider_name, at);
