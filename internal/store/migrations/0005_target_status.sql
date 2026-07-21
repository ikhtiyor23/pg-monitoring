-- Per-target collector health, upserted by the collector on every scrape
-- attempt. This is the collector's view of a target, not the target's view of
-- itself: it survives the target being unreachable, which is exactly when it
-- matters most.

CREATE TABLE IF NOT EXISTS target_status (
    target_id            BIGINT PRIMARY KEY REFERENCES targets(id) ON DELETE CASCADE,
    status               TEXT   NOT NULL CHECK (status IN ('up', 'degraded', 'down')),
    consecutive_failures INT    NOT NULL DEFAULT 0,
    last_error           TEXT   NOT NULL DEFAULT '',
    last_success_at      TIMESTAMPTZ,
    last_attempt_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    next_attempt_at      TIMESTAMPTZ,
    server_version_num   INT    NOT NULL DEFAULT 0,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
