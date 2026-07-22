// Shared API types for the pg-monitoring frontend. These mirror the backend
// contract exactly — keep in sync with the Go handlers.

// The collector's view of a target. Null on a Target means the collector has
// not attempted it yet, which is not the same as having attempted and failed.
export interface TargetStatus {
  target_id: number;
  status: "up" | "degraded" | "down";
  consecutive_failures: number;
  last_error: string;
  last_success_at: string | null;
  last_attempt_at: string;
  next_attempt_at: string | null;
  server_version_num: number;
}

export interface Target {
  id: number;
  name: string;
  host: string;
  port: number;
  dbname: string;
  username: string;
  sslmode: string;
  scrape_interval_sec: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
  status: TargetStatus | null;
}

export interface Health {
  status: string;
  time: string;
}

export interface LoginResponse {
  token: string;
  email: string;
  role: Role;
}

export type Role = "viewer" | "operator" | "admin";

export interface Me {
  id: number;
  email: string;
  role: Role;
}

// An application user as returned by /api/users. Named AppUser rather than
// User to keep it distinct from the monitored database's users.
export interface AppUser {
  id: number;
  email: string;
  role: Role;
  created_at: string;
}

export interface TestResult {
  ok: boolean;
  server_version?: string;
  error?: string;
}

// --- P3: slow queries -------------------------------------------------------

export interface Statement {
  queryid: number | null;
  query: string;
  calls: number;
  total_exec_ms: number;
  mean_exec_ms: number;
  rows: number;
  shared_blks_hit: number;
  shared_blks_read: number;
}

// The EXPLAIN response carries PostgreSQL's own JSON plan verbatim.
export interface ExplainResult {
  plan: unknown;
}

// --- P4: schema explorer ----------------------------------------------------

export interface DatabaseInfo {
  datname: string;
  size_bytes: number;
}

export interface TableInfo {
  schema: string;
  name: string;
  total_bytes: number;
  table_bytes: number;
  indexes_bytes: number;
  toast_bytes: number;
  live_tuples: number;
  dead_tuples: number;
  last_vacuum: string | null;
  last_autovacuum: string | null;
  last_analyze: string | null;
  seq_scan: number | null;
  idx_scan: number | null;
}

export interface IndexInfo {
  schema: string;
  table: string;
  name: string;
  idx_scan: number;
  size_bytes: number;
}

export interface DuplicateIndexGroup {
  indexes: string[];
  index_count: number;
  total_bytes: number;
}

export interface TableBloat {
  schema: string;
  name: string;
  real_bytes: number;
  bloat_bytes: number;
  bloat_pct: number;
}

// --- P5: sessions and locks -------------------------------------------------

export interface Session {
  pid: number;
  datname: string | null;
  usename: string | null;
  application_name: string;
  client_addr: string | null;
  state: string | null;
  wait_event_type: string | null;
  wait_event: string | null;
  backend_type: string;
  xact_start: string | null;
  query_start: string | null;
  state_change: string | null;
  duration_seconds: number | null;
  query: string;
}

export interface BlockingEdge {
  blocked_pid: number;
  blocking_pid: number;
  blocked_query: string;
  blocking_query: string;
  blocked_duration_seconds: number | null;
}

export interface BlockNode {
  pid: number;
  query: string;
  waited_by: BlockNode[];
}

export interface BlockingResponse {
  edges: BlockingEdge[];
  roots: BlockNode[];
}

// A cancel/terminate result. signaled === false means the backend was already
// gone, which is not an error.
export interface SignalResult {
  pid: number;
  signaled: boolean;
}

// --- P6: replication, vacuum, wait events, config, health -------------------

export interface ReplicationStat {
  pid: number;
  usename: string | null;
  application_name: string;
  client_addr: string | null;
  state: string | null;
  sync_state: string | null;
  lag_bytes: number | null;
  write_lag_seconds: number | null;
  flush_lag_seconds: number | null;
  replay_lag_seconds: number | null;
}

// The replication view reports the server's own role as well as its downstream
// servers: an empty standby list means something different on a primary (none
// attached) than on a standby (end of the chain).
export interface ReplicationResponse {
  in_recovery: boolean;
  standbys: ReplicationStat[];
}

export interface ReplicationSlot {
  slot_name: string;
  active: boolean;
  restart_lsn: string | null;
  retained_bytes: number | null;
}

export interface VacuumProgress {
  pid: number;
  datname: string | null;
  relation: string;
  phase: string;
  heap_blks_total: number;
  heap_blks_scanned: number;
  heap_blks_vacuumed: number;
  progress_pct: number;
}

export interface VacuumNeed {
  schema: string;
  name: string;
  live_tuples: number;
  dead_tuples: number;
  dead_pct: number;
  last_autovacuum: string | null;
  last_vacuum: string | null;
}

export interface XIDAge {
  relation: string;
  xid_age: number;
  relkind: string;
}

export interface WaitEvent {
  type: string;
  event: string;
  count: number;
}

export interface Setting {
  name: string;
  setting: string;
  unit: string | null;
  category: string;
  context: string;
  source: string;
  // Null for parameters whose default is decided at initdb time (config_file,
  // data_directory, hba_file, ident_file, external_pid_file,
  // timezone_abbreviations).
  boot_val: string | null;
  short_desc: string;
  non_default: boolean;
}

export type HealthStatus = "ok" | "warn" | "crit";

export interface HealthCheck {
  name: string;
  status: HealthStatus;
  value: number;
  message: string;
}

export interface HealthReport {
  score: number;
  status: HealthStatus;
  checks: HealthCheck[];
}

// --- Audit trail ------------------------------------------------------------

// One recorded state-changing action. target_name is the name captured when
// the action happened, so the entry stays readable after a rename or delete.
export interface AuditEntry {
  id: number;
  at: string;
  actor: string;
  action: string;
  target_id: number | null;
  target_name: string | null;
  detail: Record<string, unknown>;
  succeeded: boolean;
  error: string | null;
}
