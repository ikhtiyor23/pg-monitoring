// Typed wrappers for the per-target troubleshooting endpoints (P3-P6). The
// metric history endpoints live in ./metrics; this module covers everything
// that runs live against the monitored target.
//
// Each function is a thin call so pages can hand it straight to react-query as
// a queryFn without an extra closure.

import { api } from "./api";
import type {
  AppUser,
  AuditEntry,
  DatabaseInfo,
  DuplicateIndexGroup,
  ExplainResult,
  HealthReport,
  IndexInfo,
  ReplicationResponse,
  ReplicationSlot,
  Role,
  Session,
  BlockingResponse,
  Setting,
  SignalResult,
  Statement,
  TableBloat,
  TableInfo,
  VacuumNeed,
  VacuumProgress,
  WaitEvent,
  XIDAge,
} from "./types";

// --- P3: slow queries -------------------------------------------------------

export const getStatements = (id: number, limit = 50) =>
  api<Statement[]>(`/targets/${id}/statements?limit=${limit}`);

export const resetStatements = (id: number) =>
  api<void>(`/targets/${id}/statements/reset`, { method: "POST" });

export const explain = (id: number, query: string, analyze: boolean) =>
  api<ExplainResult>(`/targets/${id}/explain`, {
    method: "POST",
    body: JSON.stringify({ query, analyze }),
  });

// --- P4: schema explorer ----------------------------------------------------

export const getDatabases = (id: number) =>
  api<DatabaseInfo[]>(`/targets/${id}/databases`);

export const getTables = (id: number) => api<TableInfo[]>(`/targets/${id}/tables`);

export const getIndexes = (id: number) => api<IndexInfo[]>(`/targets/${id}/indexes`);

export const getUnusedIndexes = (id: number) =>
  api<IndexInfo[]>(`/targets/${id}/indexes/unused`);

export const getDuplicateIndexes = (id: number) =>
  api<DuplicateIndexGroup[]>(`/targets/${id}/indexes/duplicate`);

export const getTableBloat = (id: number) =>
  api<TableBloat[]>(`/targets/${id}/bloat/tables`);

// --- P5: sessions and locks -------------------------------------------------

export const getSessions = (id: number) => api<Session[]>(`/targets/${id}/sessions`);

export const getBlocking = (id: number) =>
  api<BlockingResponse>(`/targets/${id}/blocking`);

export const cancelBackend = (id: number, pid: number) =>
  api<SignalResult>(`/targets/${id}/sessions/${pid}/cancel`, { method: "POST" });

export const terminateBackend = (id: number, pid: number) =>
  api<SignalResult>(`/targets/${id}/sessions/${pid}/terminate`, { method: "POST" });

// --- P6: replication, vacuum, wait events, config, health -------------------

export const getReplication = (id: number) =>
  api<ReplicationResponse>(`/targets/${id}/replication`);

export const getReplicationSlots = (id: number) =>
  api<ReplicationSlot[]>(`/targets/${id}/replication/slots`);

export const getVacuumProgress = (id: number) =>
  api<VacuumProgress[]>(`/targets/${id}/vacuum/progress`);

export const getVacuumNeeded = (id: number) =>
  api<VacuumNeed[]>(`/targets/${id}/vacuum/needed`);

export const getXIDAge = (id: number) => api<XIDAge[]>(`/targets/${id}/vacuum/xid-age`);

export const getWaitEvents = (id: number) =>
  api<WaitEvent[]>(`/targets/${id}/wait-events`);

// onlyNonDefault narrows pg_settings to parameters changed from their built-in
// default, which is the short list worth reviewing on an unfamiliar server.
export const getSettings = (id: number, onlyNonDefault = false) =>
  api<Setting[]>(`/targets/${id}/settings${onlyNonDefault ? "?non_default=1" : ""}`);

export const getTargetHealth = (id: number) =>
  api<HealthReport>(`/targets/${id}/health`);

// --- Audit trail ------------------------------------------------------------

// The audit trail is not scoped under a target: entries outlive the targets
// they describe, so targetId is a filter rather than part of the path.
export const getAudit = (targetId?: number, limit = 100) => {
  const q = new URLSearchParams({ limit: String(limit) });
  if (targetId !== undefined) q.set("target", String(targetId));
  return api<AuditEntry[]>(`/audit?${q.toString()}`);
};

// --- P7b: user management (admin only) --------------------------------------

export const listUsers = () => api<AppUser[]>("/users");

export const createUser = (email: string, password: string, role: Role) =>
  api<AppUser>("/users", {
    method: "POST",
    body: JSON.stringify({ email, password, role }),
  });

export const updateUser = (id: number, role: Role, password?: string) =>
  api<void>(`/users/${id}`, {
    method: "PUT",
    body: JSON.stringify({ role, password: password ?? "" }),
  });

export const deleteUser = (id: number) =>
  api<void>(`/users/${id}`, { method: "DELETE" });
