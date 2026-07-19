-- Time-series storage. Requires the timescaledb extension (present in the
-- timescale/timescaledb image).

CREATE EXTENSION IF NOT EXISTS timescaledb;

-- Generic metric samples: one row per (target, database, metric) per scrape.
-- datname is empty string for cluster-wide metrics.
CREATE TABLE IF NOT EXISTS metric_sample (
    time      TIMESTAMPTZ NOT NULL,
    target_id BIGINT      NOT NULL,
    datname   TEXT        NOT NULL DEFAULT '',
    metric    TEXT        NOT NULL,
    value     DOUBLE PRECISION NOT NULL
);

SELECT create_hypertable('metric_sample', 'time', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS metric_sample_lookup
    ON metric_sample (target_id, metric, time DESC);

-- Snapshots of pg_stat_statements per scrape. Values are cumulative counters
-- as reported; rates are derived at query time via delta over the window.
CREATE TABLE IF NOT EXISTS statement_sample (
    time             TIMESTAMPTZ NOT NULL,
    target_id        BIGINT      NOT NULL,
    datname          TEXT        NOT NULL,
    queryid          BIGINT      NOT NULL,
    query            TEXT        NOT NULL,
    calls            BIGINT      NOT NULL,
    total_exec_ms    DOUBLE PRECISION NOT NULL,
    mean_exec_ms     DOUBLE PRECISION NOT NULL,
    rows             BIGINT      NOT NULL,
    shared_blks_hit  BIGINT      NOT NULL,
    shared_blks_read BIGINT      NOT NULL
);

SELECT create_hypertable('statement_sample', 'time', if_not_exists => TRUE);

CREATE INDEX IF NOT EXISTS statement_sample_lookup
    ON statement_sample (target_id, queryid, time DESC);
