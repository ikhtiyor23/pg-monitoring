-- Continuous aggregates (rollups) and retention policies.
-- NOTE: continuous-aggregate creation cannot run inside a transaction block,
-- so the migrator executes each statement in this file separately.

-- 5-minute rollup of raw metric samples.
CREATE MATERIALIZED VIEW IF NOT EXISTS metric_sample_5m
WITH (timescaledb.continuous) AS
SELECT time_bucket('5 minutes', time) AS bucket,
       target_id,
       datname,
       metric,
       avg(value) AS avg_value,
       max(value) AS max_value,
       min(value) AS min_value
FROM metric_sample
GROUP BY bucket, target_id, datname, metric
WITH NO DATA;

-- 1-hour rollup of raw metric samples.
CREATE MATERIALIZED VIEW IF NOT EXISTS metric_sample_1h
WITH (timescaledb.continuous) AS
SELECT time_bucket('1 hour', time) AS bucket,
       target_id,
       datname,
       metric,
       avg(value) AS avg_value,
       max(value) AS max_value,
       min(value) AS min_value
FROM metric_sample
GROUP BY bucket, target_id, datname, metric
WITH NO DATA;

-- Refresh policies.
SELECT add_continuous_aggregate_policy('metric_sample_5m',
    start_offset => INTERVAL '1 hour',
    end_offset   => INTERVAL '5 minutes',
    schedule_interval => INTERVAL '5 minutes',
    if_not_exists => TRUE);

SELECT add_continuous_aggregate_policy('metric_sample_1h',
    start_offset => INTERVAL '3 hours',
    end_offset   => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour',
    if_not_exists => TRUE);

-- Retention: raw 7 days, 5m rollup 30 days, 1h rollup 1 year.
SELECT add_retention_policy('metric_sample',    INTERVAL '7 days',   if_not_exists => TRUE);
SELECT add_retention_policy('statement_sample', INTERVAL '7 days',   if_not_exists => TRUE);
SELECT add_retention_policy('metric_sample_5m', INTERVAL '30 days',  if_not_exists => TRUE);
SELECT add_retention_policy('metric_sample_1h', INTERVAL '365 days', if_not_exists => TRUE);
