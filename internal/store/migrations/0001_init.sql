-- Config / metadata tables for the pg-monitoring app itself.

CREATE TABLE IF NOT EXISTS app_users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS targets (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name                TEXT NOT NULL UNIQUE,
    host                TEXT NOT NULL,
    port                INT  NOT NULL DEFAULT 5432,
    dbname              TEXT NOT NULL DEFAULT 'postgres',
    username            TEXT NOT NULL,
    password_enc        TEXT NOT NULL,
    sslmode             TEXT NOT NULL DEFAULT 'prefer',
    scrape_interval_sec INT  NOT NULL DEFAULT 15,
    enabled             BOOLEAN NOT NULL DEFAULT true,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
