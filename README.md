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

**It has roles.** Every user carries one of `viewer`, `operator` or `admin`.
Viewers read everything, including plain `EXPLAIN`. Operators additionally
cancel and terminate backends, reset statement statistics and run
`EXPLAIN ANALYZE`, which executes the statement on the target. Admins
additionally manage targets and users. The role is read from the database on
every request rather than carried in the token, so a demotion takes effect
immediately instead of at the demoted user's next login. Existing installs
upgrade with their single user as an admin.

User management lives at `/api/users` and on the UI's Users page, both
admin-only. The last admin cannot be demoted or deleted, and nobody can delete
their own account — both are enforced inside one database transaction, so two
concurrent demotions cannot slip past each other.

## Roadmap

- **P0** ✅ Scaffold: compose, migrations, CI, skeleton api/collector/web.
- **P1** ✅ Target management + app auth.
- **P2** ✅ Collector + metric history API + live dashboard.
- **P3** ✅ Slow query analysis + EXPLAIN.
- **P4** ✅ Schema / table / index / bloat explorer.
- **P5** ✅ Sessions + lock blocking tree + cancel/terminate.
- **P6** ✅ Replication, vacuum/wraparound, wait events, config inspector, health score.
- **Hardening** ✅ Target connection guards, audit trail, login throttling,
  closed-by-default CORS. Verified end to end against the dev stack, including
  a streaming standby.
- **P7a** ✅ Structured logging, self-observability (System page + optional
  Prometheus endpoint), collector backoff with per-target status, integration
  test harness.
- **P7b** ✅ Roles (viewer / operator / admin) enforced from the store on every
  request, admin-only user management, and role-aware UI.
- **Next** P7c alerting (thresholds → Slack/email/webhook). See "Not yet
  production-ready" below for what else is missing.

## Not yet production-ready

Honest list, so nobody discovers these the hard way:

- **User management is not audited.** `audit_log` rows are keyed to a target,
  and creating or demoting a user has no target. Recording user changes needs
  the audit schema to allow a null target, which lands with the alerting work.
- **Integration tests cover the store, the collector and the role gates, not
  every endpoint.** `go test ./... -tags integration` starts real PostgreSQL
  containers and drives the real router for authorization; the per-endpoint
  response bodies are still verified by hand.
- **Large result sets are unpaginated.** `/tables`, `/indexes` and `/settings`
  return everything the catalog has.

## API

Everything below is mounted under `/api` and requires a bearer token, except
`/api/health` and `/api/auth/login`.

| Method | Path | Purpose |
|--------|------|---------|
| GET    | `/health` | app liveness (store ping) |
| POST   | `/auth/login` | exchange credentials for a JWT |
| GET    | `/auth/me` | the caller's id, email and current role |
| GET/POST/PUT/DELETE | `/users`, `/users/{id}` | user management (admin only) |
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
| GET    | `/targets/{id}/replication` | server role + connected standbys and lag |
| GET    | `/targets/{id}/replication/slots` | slots + retained WAL |
| GET    | `/targets/{id}/vacuum/progress` | in-flight VACUUMs |
| GET    | `/targets/{id}/vacuum/needed` | tables by dead tuples |
| GET    | `/targets/{id}/vacuum/xid-age` | wraparound risk per relation |
| GET    | `/targets/{id}/wait-events` | waiting backends by wait event |
| GET    | `/targets/{id}/settings?non_default=1` | pg_settings inspector |
| GET    | `/targets/{id}/health` | derived 0-100 health score |
| GET    | `/audit?target=&limit=` | audit trail of state-changing actions |

Reads are open to any signed-in user. The write routes carry a role
requirement: target CRUD and the connectivity tests are admin, and cancel,
terminate, the statement-stats reset and `EXPLAIN ANALYZE` are operator. A
caller below the required role gets a 403 — see "It has roles" above.

The replication views work on a standby as well as a primary: the SQL picks its
WAL reference point from `pg_is_in_recovery()`, and the response reports the
server's own role as `in_recovery` so an empty standby list is unambiguous.
Catalog-scoped views (tables, indexes, bloat, xid-age) only see the database in
the target's DSN.

## Operating safely

This tool connects to other people's production databases and can cancel their
queries. Four things follow from that.

**It bounds what it costs a target.** Every connection is opened with
`application_name=pg-monitoring` and with `statement_timeout`, `lock_timeout`
and `idle_in_transaction_session_timeout` set as startup parameters, so
PostgreSQL enforces them on the target rather than this process — they hold
even if the collector hangs or is killed mid-query. Pools are capped at three
connections per target and keep no idle connections. Tune via `TARGET_*` in
`.env`.

**It records what it changed.** Cancelling a query, terminating a backend and
resetting query statistics are written to `audit_log` with the acting user, the
target, the outcome and the error if any — readable at `/api/audit` and on the
UI's Server → Audit tab. Read-only views are deliberately not recorded. Entries
keep the target's name as it was, so they survive a rename or a delete.

**It throttles login.** Password checking is bcrypt, so an unthrottled login
route is both a brute-force target and a way to saturate the API's CPUs. Ten
attempts per address per minute, then `429` with `Retry-After`. The limiter is
per process; behind several API replicas an attacker gets one window per
replica.

**It does not open CORS by default.** The shipped deployment serves the UI and
proxies `/api` from one origin, so no cross-origin access is needed. Set
`CORS_ORIGINS` only when the UI is hosted separately.

**It reports on itself.** Both binaries keep a small registry of their own
counters and flush it into the app's own hypertable under the reserved
`target_id = 0`, readable on the UI's System page. The producing process is
written into `datname`, so `api` and `collector` stay separate series rather
than overwriting each other. Set `METRICS_ADDR` to also expose the same numbers
in Prometheus text format. Logs are JSON by default (`LOG_FORMAT=text` for
local reading) and every API line carries the chi request id and the
authenticated user.

**It backs off from a target it cannot reach.** Consecutive scrape failures
double the retry delay up to five minutes, with ±20% jitter so that targets
failing together do not retry in lockstep. Each target's reachability is stored
in `target_status` and shown on the Targets page as `up`, `degraded` or `down`.

## License

MIT
