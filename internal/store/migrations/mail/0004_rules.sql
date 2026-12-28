-- What rules made of a mail. The original stays in bodies.
CREATE TABLE versions (
  id         INTEGER PRIMARY KEY,
  message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
  content    BLOB NOT NULL
) STRICT;
CREATE INDEX versions_message ON versions (message_id);

-- NULL: the original.
ALTER TABLE deliveries ADD COLUMN version_id INTEGER;
-- NULL: the sender of the message.
ALTER TABLE deliveries ADD COLUMN mail_from TEXT;
-- The name of the routing rule.
ALTER TABLE deliveries ADD COLUMN route TEXT NOT NULL DEFAULT '';
-- What the transform rules did, as JSON.
ALTER TABLE deliveries ADD COLUMN edits TEXT NOT NULL DEFAULT '';
-- When a provider got the mail without answering. fallback: the next one may have it after a second try.
-- same: only this one. never: give up.
ALTER TABLE deliveries ADD COLUMN on_uncertain TEXT NOT NULL DEFAULT 'same';
