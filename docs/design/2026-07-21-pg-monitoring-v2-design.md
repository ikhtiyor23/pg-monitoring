# pg-monitoring v2 — design

Date: 2026-07-21
Status: approved for P7; P8–P10 are roadmap-level and get their own specs.

## Context

P0–P6 and a hardening pass are complete: target management, collector, metric
history, slow queries, EXPLAIN, schema explorer, sessions and locks,
replication, vacuum, wait events, config inspector, health score, audit trail,
login throttling, connection guards. Everything has been verified by hand
against the dev stack.

The tool is now a good *dashboard*. It is not yet something a team can run in
production, for three reasons:

1. **Nobody is told when something breaks.** There is no alerting. A dashboard
   that requires a human to be looking at it is not a monitoring system.
2. **It cannot be operated safely by more than one person.** A single app user
   means anyone who can log in can terminate backends on every target.
3. **It cannot be debugged when it misbehaves.** Unstructured logs, no
   self-metrics, and a collector that retries a dead target at full rate.

v2 closes those gaps and then builds a layer of analysis on top that
distinguishes this tool from a generic metrics dashboard.

## Goals

- A team can run this against production databases and be paged when something
  is wrong.
- When it pages, the notification carries enough context that the responder
  does not start from a blank dashboard.
- The tool is observable in its own right, using its own UI.
- Roles exist, so read-only access is genuinely read-only.

## Non-goals

- Replacing Prometheus/Grafana for non-Postgres monitoring. This tool is
  Postgres-specific and stays that way.
- Agent-based collection. Agentless is a defining constraint.
- Horizontal scale-out of the collector. One collector process is assumed;
  where that assumption is load-bearing (alert evaluation, rate limiting) it is
  called out explicitly.

## Phases

| Phase | Contents | Rationale for the ordering |
|-------|----------|----------------------------|
| **P7 Foundation + Alerting** | structured logging, self-observability, collector backoff, RBAC, alert engine, integration tests | Logging and metrics are what every later phase is debugged with. RBAC migrates `app_users`, so it lands before other tables reference users. Alerting is the spine the intelligence layer plugs into. |
| **P8 Intelligence** | anomaly baselines, incident snapshot and replay, query regression detection | Anomaly detection ships as a new *rule kind* in the P7 engine. Incident capture is triggered by a P7 alert transition. Regression detection reuses the baseline code. |
| **P9 Advisory + Scale** | index/config advisor, capacity forecasting, fleet view, pagination | The advisor consumes P8 baselines. Fleet view and pagination are the same problem — result sets that outgrew the UI. |
| **P10 Experience** | design overhaul, command palette, keyboard-first navigation | Design work applies to finished features, not half-built ones. |

The rest of this document specifies **P7**. P8–P10 are sketched at the end so
the P7 interfaces are built with them in mind, but each gets its own spec.

---

# P7 — Foundation and Alerting

## 1. Structured logging

**Problem.** `log.Printf` throughout. No levels, no correlation, nothing that
survives a trip to a log aggregator.

**Design.** Standard library `log/slog` with a JSON handler, configured once in
each `main` and passed down. No logging framework dependency.

- `internal/logging` exposes `New(level string) *slog.Logger` and a chi
  middleware that opens a request-scoped logger.
- The API already installs `middleware.RequestID`. The logging middleware pulls
  that id and logs one line per request: `request_id`, `method`, `path`,
  `status`, `dur_ms`, `user` (empty when unauthenticated), `bytes`.
- The collector logs per scrape: `target_id`, `target`, `metrics`, `dur_ms`,
  `err`, plus `consecutive_failures` when non-zero.
- `LOG_LEVEL` env var (`debug|info|warn|error`), default `info`. `LOG_FORMAT`
  (`json|text`), default `json`; `text` exists so the dev stack stays readable.

**Boundary.** Packages take a `*slog.Logger` as a constructor argument. No
package-level logger, no global. Packages that currently call `log.Printf`
(`collect`, `target`, `store`, the http packages) gain a logger field.

**Errors.** Logging never changes control flow. A handler that cannot log still
serves the request.

## 2. Self-observability

**Problem.** The app exposes nothing about itself. A collector failing every
scrape is visible only by reading its logs.

**Design.** The tool monitors itself *in its own UI*, using the storage it
already has, and additionally exposes a Prometheus endpoint for people who want
to scrape it.

- `internal/selfstat` keeps an in-process registry of counters and gauges:
  scrape duration per target, scrape errors, samples written, store write
  latency, API request count and latency by route class, active target pools,
  goroutine count, heap bytes.
- A ticker in each process flushes the registry into `metric_sample` under the
  reserved `target_id = 0`, with metric names prefixed `pgmon_`. `targets.id`
  is `GENERATED ALWAYS AS IDENTITY` and starts at 1, so 0 can never collide
  with a real target.
- Reads go through the existing metric history API. The UI gains a **System**
  page that renders these series with the existing chart components. No new
  storage, no new query path.
- `METRICS_ADDR` (default empty, meaning off) starts a second HTTP listener
  serving the same registry in Prometheus text format. Off by default because
  the shipped deployment needs nothing external.

**Trade-off considered.** Prometheus-only was simpler but contradicts the
project's agentless, no-external-stack premise, and would mean the tool's own
health is the one thing its UI cannot show. Self-target-only was cheaper but
strands anyone with an existing Prometheus. Doing both costs one small adapter
over a registry that has to exist either way.

**Retention.** `target_id = 0` samples ride the existing retention policies. No
special casing.

## 3. Collector backoff and target status

**Problem.** `runWorker` retries on a fixed ticker regardless of failure, and
`haveVer` means the server version is detected once and never refreshed — a
target upgraded from 15 to 16 keeps being scraped with 15's queries until the
collector restarts.

**Design.**

- Per-worker failure counter. On a failed scrape, the next attempt waits
  `min(interval * 2^failures, 5m)` with ±20% jitter. Any success resets the
  counter to zero and returns to the configured interval.
- Version detection is retried whenever the pool is re-established and,
  regardless, re-checked every 100 successful scrapes. Cheap query, and it
  removes a class of stale-behaviour bug that is very hard to diagnose.
- Worker state (`up | degraded | down`, consecutive failures, last error, last
  success time, current interval) is published to the store in a new
  `target_status` table, upserted per target. `degraded` means at least one
  failure but a success within the last 5 minutes; `down` means no success in
  5 minutes.
- `GET /api/targets` includes status, so the target list shows health without
  a second call. A `target down` builtin alert rule (section 5) fires from the
  same data.

## 4. RBAC

**Problem.** One user, no roles. The audit trail records who terminated a
backend but nothing prevents anyone from doing it.

**Design.**

- Migration `0005_roles.sql`: `ALTER TABLE app_users ADD COLUMN role TEXT NOT
  NULL DEFAULT 'admin'` plus a check constraint on
  `('admin','operator','viewer')`. Existing installs have exactly one user, who
  should stay an admin, so the default is the correct migration behaviour.
- Roles:

  | Role | Can |
  |------|-----|
  | `viewer` | every read endpoint |
  | `operator` | viewer, plus cancel/terminate backends, reset statement stats, `EXPLAIN ANALYZE`, ack and silence alerts |
  | `admin` | operator, plus target CRUD, user CRUD, alert rule and channel CRUD |

- `auth.RequireRole(min Role)` middleware, applied per route group. It reads
  the user's role from the **store**, not from the token. Roles therefore take
  effect immediately rather than at the next login, and a demoted user cannot
  keep operator rights until their JWT expires. The lookup is a primary-key-ish
  read on a unique email index; if it ever shows up in profiles, a small TTL
  cache goes in front of it, not a claim in the token.
- `EmailFromContext` gains a sibling `UserFromContext` carrying id, email and
  role, populated once by `RequireAuth`.
- User management: `GET/POST/PUT/DELETE /api/users`, admin-only. A user cannot
  delete themselves or demote the last admin — both are checked in the store
  inside one transaction, not in the handler.
- UI: a Users tab under settings, and controls the current role cannot use are
  hidden rather than shown-and-failing.

**Note on `EXPLAIN ANALYZE`.** It is classified as an operator action because
it executes the statement on the target. Plain `EXPLAIN` stays a viewer action.

## 5. Alert engine

The core of P7.

### 5.1 Data model

Migration `0006_alerting.sql`:

- **`notification_channels`** — `id`, `name`, `kind` (`slack|webhook|email`),
  `config_enc` (encrypted with the existing AES-256-GCM cipher, since it holds
  webhook URLs and SMTP passwords), `enabled`, timestamps.
- **`alert_rules`** — `id`, `name`, `kind` (`threshold|builtin`), `target_id`
  (nullable; null means all targets), `metric`, `datname` filter (nullable),
  `window_sec`, `aggregation` (`avg|max|min|last`), `comparator`
  (`gt|gte|lt|lte`), `threshold`, `for_sec`, `severity`
  (`info|warning|critical`), `builtin_key` (nullable), `enabled`,
  `channel_ids` (bigint array), `renotify_sec`, timestamps.
- **`alert_state`** — one row per live alert, keyed by `fingerprint`
  (hash of rule id + target id + datname): `status` (`pending|firing`),
  `since`, `last_eval`, `last_value`, `last_notified`, `acked_by`, `acked_at`.
- **`alert_events`** — append-only history: `fingerprint`, `rule_id`,
  `target_id`, `datname`, `transition` (`fired|resolved|acked|silenced`),
  `value`, `severity`, `at`, plus a denormalised `rule_name` and `target_name`
  so events survive a rename or delete, matching how `audit_log` already
  behaves.
- **`alert_silences`** — `id`, matcher (`rule_id` and/or `target_id`, both
  nullable), `starts_at`, `ends_at`, `reason`, `created_by`.
- **`notification_deliveries`** — `alert_event_id`, `channel_id`, `attempt`,
  `status`, `error`, `at`. Delivery failures are themselves diagnosable.

### 5.2 Evaluation

**Placement.** The evaluator runs as a goroutine inside the **collector**
process, not a new service. The collector already owns a scheduler, a store
handle and a target registry; a third deployable would add operational surface
for no benefit. This choice assumes a single collector — running two would
double-evaluate and double-notify. That assumption is documented in the README
alongside the existing single-process rate-limiter caveat.

**Loop.** Every `ALERT_EVAL_INTERVAL` (default 30s):

1. Load enabled rules and active silences.
2. For each rule, run one SQL query against `metric_sample` (or the 5m cagg
   when `window_sec >= 300`) that returns the aggregated value per
   `(target_id, datname)` in scope. Rules scoped to all targets evaluate every
   target in a single query rather than one query per target.
3. Compare against the threshold to get a per-fingerprint boolean.
4. Feed the boolean into the state machine.

**State machine.** `ok → pending → firing → resolved`.

- A breach moves `ok → pending` and records `since`.
- `pending` becomes `firing` once the breach has held for `for_sec`. This is
  what stops a single spike from paging anyone.
- Recovery from `pending` returns to `ok` silently — no notification, no event.
- Recovery from `firing` writes a `resolved` event and sends a resolve
  notification.
- While `firing`, a notification repeats every `renotify_sec` unless the alert
  is acked or covered by a silence.

**Builtin rules.** Users should not have to hand-write the rules that matter
for every Postgres. Shipped as seeded rows with `kind='builtin'`, editable and
disableable but present from first boot:

| `builtin_key` | Fires on |
|---------------|----------|
| `target_down` | no successful scrape in 5 minutes (`target_status`) |
| `replication_lag` | standby lag above threshold |
| `xid_wraparound` | max relation XID age above threshold |
| `blocked_sessions` | count of lock-blocked backends sustained |
| `dead_tuple_ratio` | dead/live tuple ratio above threshold |
| `connection_saturation` | backends as a fraction of `max_connections` |
| `health_score` | derived health score below threshold |

Builtins evaluate through the same state machine; only their value-producing
query differs. `internal/alert` defines a `Evaluator` interface with one
implementation per rule kind, so P8's anomaly kind is an added implementation
rather than a modified one.

### 5.3 Notification

`internal/notify` defines:

```go
type Notification struct {
    Fingerprint string
    Rule        string
    Target      string
    Severity    string
    Transition  string // fired | resolved
    Value       float64
    Threshold   float64
    Since       time.Time
    URL         string // deep link into the UI
}

type Notifier interface {
    Send(ctx context.Context, n Notification) error
}
```

Implementations: `slack` (incoming webhook, Block Kit payload), `webhook`
(POST JSON, optional bearer or HMAC signature header), `email` (SMTP with
STARTTLS).

- Sending happens on a worker with a bounded queue. A slow or dead channel
  never blocks evaluation.
- Retries: 3 attempts, exponential backoff, each attempt recorded in
  `notification_deliveries`.
- `POST /api/channels/{id}/test` sends a synthetic notification so a channel
  can be verified at configuration time rather than during an incident.
- Every notification carries a deep link. In P8 that link points at the
  incident snapshot; in P7 it points at the target's dashboard scrolled to the
  alert's time window.

### 5.4 API

All under `/api`, all authenticated.

| Method | Path | Role | Purpose |
|--------|------|------|---------|
| GET/POST/PUT/DELETE | `/alert-rules`, `/alert-rules/{id}` | admin (write), viewer (read) | rule CRUD |
| GET/POST/PUT/DELETE | `/channels`, `/channels/{id}` | admin | channel CRUD (config never returned in full — secrets are redacted on read) |
| POST | `/channels/{id}/test` | admin | send a test notification |
| GET | `/alerts` | viewer | active alerts (pending + firing) |
| GET | `/alerts/events?target=&rule=&from=&to=&limit=` | viewer | history |
| POST | `/alerts/{fingerprint}/ack` | operator | acknowledge, stop renotify |
| GET/POST/DELETE | `/silences`, `/silences/{id}` | operator | silence CRUD |

Rule creation, channel changes, acks and silences are written to the existing
`audit_log`, because they change what the system will and will not tell people.

### 5.5 UI

New **Alerts** section with three tabs:

- **Active** — cards grouped by severity; each shows rule, target, current
  value against threshold, duration, ack state, and buttons to ack or silence.
- **Rules** — table plus an editor. The editor previews the rule against the
  last 24 hours of stored data before saving, showing how many times it would
  have fired. A rule that would have fired 400 times yesterday is a rule the
  author wants to know about before it starts paging.
- **Channels** — configuration plus a test button.

A persistent header badge shows the count of firing alerts across all targets,
so alerts are visible from any page.

## 6. Quality

**Integration tests.** `testcontainers-go` brings up a real TimescaleDB and a
real plain-Postgres target. Tagged `//go:build integration` so unit tests stay
fast, and run as a separate CI job.

Coverage:
- migrations apply cleanly from empty, and are idempotent on re-run
- `collect.ScrapeMetrics` against a live Postgres returns the expected metric
  names, and `InsertSamples` round-trips them
- the alert evaluator: seed samples that breach a rule, assert `pending`, then
  `firing` after `for_sec`, then `resolved` — with a fake clock, not sleeps
- RBAC: a viewer token gets 403 on terminate; an operator gets through
- router smoke test across every registered route with a real store

**Frontend lint.** `web` has no `eslint.config.js` and no typescript-eslint
dependency, so `npm run lint` fails and CI does not run it. Add flat-config
ESLint with `typescript-eslint`, `react-hooks` and `react-refresh`, fix what it
finds, and add the lint job to CI.

## 7. Rollout and risk

- Migrations `0005` and `0006` are additive. `0005` defaults existing users to
  `admin`, so an upgrade does not lock anyone out.
- The alert engine ships **disabled by default** (`ALERTING_ENABLED=false`).
  Builtin rules are seeded but inactive. An operator turns it on after
  configuring at least one channel, which avoids a first-boot notification
  storm from a fresh install's empty history.
- The riskiest piece is notification loops — a flapping target producing
  hundreds of messages. Three mechanisms guard against it: `for_sec`,
  `renotify_sec`, and silences. The rule editor's backtest makes the risk
  visible before a rule is saved.

---

# P8–P10 (sketch)

These get their own specs. Recorded here only so P7's interfaces do not have to
be reopened.

**P8 Intelligence.**
- *Anomaly baselines* — per `(target, metric, datname)`, an EWMA plus
  hour-of-week seasonal profile computed from the 5m/1h continuous aggregates,
  stored in a `metric_baseline` table refreshed hourly. Deviation expressed in
  robust z-scores (median/MAD, so one outage does not poison the baseline).
  Ships as `alert_rules.kind='anomaly'` — a new `Evaluator` implementation, no
  change to the state machine.
- *Incident snapshot and replay* — on an `ok → firing` transition the collector
  captures sessions, the lock blocking tree, wait events and top statements
  into an `incident_snapshot` table keyed by the alert fingerprint, and repeats
  the capture while the alert stays firing. The UI renders a scrubber over an
  incident's snapshots. This is the feature that separates this tool from a
  metrics dashboard: the notification does not say "CPU is high", it links to
  what the database was actually doing at that second.
- *Query regression detection* — per `queryid`, compare current mean execution
  time against its baseline, correlate the change point with EXPLAIN plan
  changes and index events, and surface "this query became 8× slower at 14:02".

**P9 Advisory + Scale.**
- Index advisor (missing, unused, duplicate, with estimated write cost),
  config advisor computed from observed workload rather than machine size
  alone, capacity forecasting (disk and XID exhaustion ETA by linear fit over
  the 1h rollups), fleet view ranking every target by risk, and cursor
  pagination for `/tables`, `/indexes`, `/settings`.

**P10 Experience.**
- Design overhaul, command palette, keyboard-first navigation.

## Open questions

None blocking P7.
