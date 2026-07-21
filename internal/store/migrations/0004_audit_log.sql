-- Audit trail for actions this tool performs ON a monitored target.
--
-- Everything recorded here changes state on someone else's database: cancelling
-- a query, disconnecting a backend, discarding query statistics. When a
-- production incident is reconstructed later, "who killed that backend at
-- 03:14" must be answerable from this table alone.
--
-- Read-only views are deliberately NOT recorded: they change nothing, and
-- logging every page view would bury the entries that matter.

CREATE TABLE IF NOT EXISTS audit_log (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor      TEXT NOT NULL,           -- app user's email, from the JWT subject
    action     TEXT NOT NULL,           -- e.g. 'session.terminate'
    target_id  BIGINT,                  -- not a FK: the entry outlives the target
    target_name TEXT,                   -- name at the time, so it survives a rename
    detail     JSONB NOT NULL DEFAULT '{}'::jsonb,
    succeeded  BOOLEAN NOT NULL,
    error      TEXT
);

-- The reading pattern is "most recent first", optionally narrowed to one target.
CREATE INDEX IF NOT EXISTS audit_log_at_idx ON audit_log (at DESC);
CREATE INDEX IF NOT EXISTS audit_log_target_at_idx ON audit_log (target_id, at DESC);
