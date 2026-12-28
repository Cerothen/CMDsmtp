-- The DKIM-Signature line, which goes above everything else.
ALTER TABLE deliveries ADD COLUMN signature TEXT NOT NULL DEFAULT '';
