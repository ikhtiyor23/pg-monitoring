# pg-monitoring

Self-hosted, **agentless** PostgreSQL monitoring & troubleshooting platform with
its own UI and backend — no Grafana, no Prometheus. Connect any number of target
Postgres instances by user/password; it scrapes the statistics views, stores
time-series history in TimescaleDB, and gives deep troubleshooting tools.

## Stack

| Layer     | Tech                                              |
|-----------|---------------------------------------------------|
| Backend   | Go (api + collector), pgx, chi, JWT               |
| Frontend  | React + Vite + TypeScript, Tailwind, uPlot        |
| Storage   | TimescaleDB (hypertables, continuous aggregates)  |
| Delivery  | Docker Compose                                    |

## Architecture

```
        ┌─────────┐        ┌───────────┐
Browser │  web    │──/api─▶│    api    │──┐
        │ (nginx) │  ws    │ (Go)      │  │   ┌──────────────┐
        └─────────┘        └───────────┘  ├──▶│ TimescaleDB  │
                           ┌───────────┐  │   │ (app store)  │
        target DBs ◀───────│ collector │──┘   └──────────────┘
        (pg_stat_*)        │ (Go)      │
                           └───────────┘
```

- **api** — REST + WebSocket: target CRUD (encrypted creds), metric history,
  on-demand live queries (sessions/locks/EXPLAIN/schema), app auth. Runs
  migrations on startup.
- **collector** — one goroutine per enabled target; scrapes `pg_stat_*` views on
  a schedule into TimescaleDB.
- **web** — React SPA served by nginx, which proxies `/api`.
- **timescaledb** — the app's own store (config tables + metric hypertables +
  rollups + retention).

## Quick start (dev)

Requires Docker.

```bash
cp .env.example .env
# Generate secrets and paste them into .env:
openssl rand -base64 32   # -> MASTER_KEY
openssl rand -base64 48   # -> JWT_SECRET

# Bring up the stack plus a demo target under pgbench load:
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

- UI:  http://localhost:8081
- API: http://localhost:8080/api/health

Then add a target pointing at the demo instance:
host `demo-postgres`, port `5432`, db `demo`, user `demo`, password `demo`.

## Local development (without full stack)

```bash
# Backend (needs a reachable TimescaleDB; e.g. `docker compose up timescaledb`)
go run ./cmd/api
go run ./cmd/collector

# Frontend (proxies /api to localhost:8080)
cd web && npm install && npm run dev
```

## Monitoring role on targets (least privilege)

The app only needs read access plus the built-in monitoring role. On each target:

```sql
CREATE ROLE pgmon LOGIN PASSWORD '...';
GRANT pg_monitor TO pgmon;
-- For pg_stat_statements: install once per database you want query stats from.
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
```

Destructive troubleshooting actions (cancel/terminate a backend) require the
target role to be allowed to call `pg_cancel_backend` / `pg_terminate_backend`.

## Security

- Target credentials are encrypted at rest with AES-256-GCM (`MASTER_KEY`).
- App auth uses JWT (`JWT_SECRET`); passwords hashed with bcrypt.
- Never commit `.env`.

## Roadmap

- **P0** ✅ Scaffold: compose, migrations, CI, skeleton api/collector/web.
- **P1** ✅ Target management + app auth.
- **P2** ✅ Collector + metric history API. *(dashboard UI pending)*
- **P3** ✅ Slow query analysis + EXPLAIN.
- **P4** ✅ Schema / table / index / bloat explorer.
- **P5** ✅ Sessions + lock blocking tree + cancel/terminate.
- **P6** ✅ Replication, vacuum/wraparound, wait events, config inspector, health score.
- **Next** UI for P2-P6: the API surface below is complete, the SPA still only
  ships login + target management.
- **Later** Alerting (thresholds → Slack/email/webhook).

## API

Everything below is mounted under `/api` and requires a bearer token, except
`/api/health` and `/api/auth/login`.

| Method | Path | Purpose |
|--------|------|---------|
| GET    | `/health` | app liveness (store ping) |
| POST   | `/auth/login` | exchange credentials for a JWT |
| GET/POST/PUT/DELETE | `/targets`, `/targets/{id}` | target CRUD |
| POST   | `/targets/test`, `/targets/{id}/test` | connectivity test |
| GET    | `/targets/{id}/metrics?metric=&from=&to=&step=` | stored time series |
| GET    | `/targets/{id}/latest` | latest sample per (metric, database) |
| GET    | `/targets/{id}/statements?limit=` | pg_stat_statements top-N |
| POST   | `/targets/{id}/statements/reset` | reset query statistics |
| POST   | `/targets/{id}/explain` | EXPLAIN / EXPLAIN ANALYZE (single DML statement) |
| GET    | `/targets/{id}/databases` | databases + size |
| GET    | `/targets/{id}/tables` | tables: size breakdown, tuples, vacuum times |
| GET    | `/targets/{id}/indexes` | indexes + scan counts |
| GET    | `/targets/{id}/indexes/unused` | never-scanned, non-constraint indexes |
| GET    | `/targets/{id}/indexes/duplicate` | redundant index groups |
| GET    | `/targets/{id}/bloat/tables` | estimated table bloat |
| GET    | `/targets/{id}/sessions` | live backends |
| GET    | `/targets/{id}/blocking` | lock waits: flat edges + blocking tree |
| POST   | `/targets/{id}/sessions/{pid}/cancel` | cancel the backend's query |
| POST   | `/targets/{id}/sessions/{pid}/terminate` | disconnect the backend |
| GET    | `/targets/{id}/replication` | connected standbys + lag |
| GET    | `/targets/{id}/replication/slots` | slots + retained WAL |
| GET    | `/targets/{id}/vacuum/progress` | in-flight VACUUMs |
| GET    | `/targets/{id}/vacuum/needed` | tables by dead tuples |
| GET    | `/targets/{id}/vacuum/xid-age` | wraparound risk per relation |
| GET    | `/targets/{id}/wait-events` | waiting backends by wait event |
| GET    | `/targets/{id}/settings?non_default=1` | pg_settings inspector |
| GET    | `/targets/{id}/health` | derived 0-100 health score |

The replication views call `pg_current_wal_lsn()`, which is primary-only; on a
standby they answer `409` instead of a generic error. Catalog-scoped views
(tables, indexes, bloat, xid-age) only see the database in the target's DSN.

## License

MIT
