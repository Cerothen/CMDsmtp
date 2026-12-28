-- Counts by the hour, which stay when the mail itself is deleted.
CREATE TABLE stats (
  hour   INTEGER NOT NULL, -- since 1970, in UTC
  about  TEXT NOT NULL,    -- all, client, provider, route, transform
  name   TEXT NOT NULL,
  metric TEXT NOT NULL,
  n      INTEGER NOT NULL,
  PRIMARY KEY (hour, about, name, metric)
) STRICT, WITHOUT ROWID;
