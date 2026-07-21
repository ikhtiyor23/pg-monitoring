import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ApiError } from "../lib/api";
import {
  getAudit,
  getReplication,
  getReplicationSlots,
  getSettings,
  getVacuumNeeded,
  getVacuumProgress,
  getWaitEvents,
  getXIDAge,
} from "../lib/pgapi";
import type {
  AuditEntry,
  ReplicationSlot,
  ReplicationStat,
  Setting,
  VacuumNeed,
  VacuumProgress,
  WaitEvent,
  XIDAge,
} from "../lib/types";
import {
  humanBytes,
  humanDuration,
  humanNumber,
  localTime,
  percent,
  timeAgo,
} from "../lib/format";
import { DataTable } from "../components/DataTable";
import type { Column } from "../components/DataTable";
import {
  NoTargets,
  TargetPicker,
  useSelectedTarget,
} from "../components/TargetPicker";
import { cardCls, inputCls, labelCls, pageTitleCls, pillCls, tabCls } from "../components/ui";

// Wait events and vacuum progress move quickly; both are polled live.
const REFRESH_MS = 5_000;

type TabKey = "replication" | "vacuum" | "waits" | "settings" | "audit";

const TABS: { key: TabKey; label: string }[] = [
  { key: "replication", label: "Replication" },
  { key: "vacuum", label: "Vacuum" },
  { key: "waits", label: "Wait events" },
  { key: "settings", label: "Configuration" },
  { key: "audit", label: "Audit" },
];

export function ServerPage() {
  const { targetId, targets, targetsQuery, select } = useSelectedTarget();
  const [tab, setTab] = useState<TabKey>("replication");

  if (targetsQuery.isLoading) {
    return <p className="text-white/40">Loading targets…</p>;
  }
  if (targets.length === 0) {
    return (
      <div>
        <h1 className={pageTitleCls}>Server</h1>
        <div className="mt-6">
          <NoTargets />
        </div>
      </div>
    );
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className={pageTitleCls}>Server</h1>
        <TargetPicker targets={targets} value={targetId} onChange={select} />
      </div>

      <div className="mt-4 flex flex-wrap gap-1">
        {TABS.map((t) => (
          <button
            key={t.key}
            type="button"
            className={tabCls(t.key === tab)}
            onClick={() => setTab(t.key)}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="mt-4">
        {targetId !== null && <TabBody tab={tab} targetId={targetId} />}
      </div>
    </div>
  );
}

function TabBody({ tab, targetId }: { tab: TabKey; targetId: number }) {
  switch (tab) {
    case "replication":
      return <ReplicationTab targetId={targetId} />;
    case "vacuum":
      return <VacuumTab targetId={targetId} />;
    case "waits":
      return <WaitsTab targetId={targetId} />;
    case "settings":
      return <SettingsTab targetId={targetId} />;
    case "audit":
      return <AuditTab targetId={targetId} />;
  }
}

// errorText surfaces the backend's own explanation (e.g. the 409 a standby
// answers with) and keeps anything else generic.
function errorText(err: unknown, fallback: string): string | null {
  if (!err) return null;
  return err instanceof ApiError ? err.message : fallback;
}

function ReplicationTab({ targetId }: { targetId: number }) {
  const standbys = useQuery({
    queryKey: ["replication", targetId],
    queryFn: () => getReplication(targetId),
    refetchInterval: REFRESH_MS,
  });
  const slots = useQuery({
    queryKey: ["replication-slots", targetId],
    queryFn: () => getReplicationSlots(targetId),
    refetchInterval: REFRESH_MS,
  });

  const standbyColumns: Column<ReplicationStat>[] = [
    { key: "pid", header: "PID", align: "right", render: (s) => s.pid },
    {
      key: "client",
      header: "Standby",
      render: (s) => s.application_name || s.client_addr || "—",
      title: (s) => s.client_addr ?? "",
    },
    { key: "user", header: "User", render: (s) => s.usename ?? "—" },
    {
      key: "state",
      header: "State",
      render: (s) => (
        <span className={pillCls(s.state === "streaming" ? "ok" : "warn")}>
          {s.state ?? "—"}
        </span>
      ),
    },
    { key: "sync", header: "Sync", render: (s) => s.sync_state ?? "—" },
    {
      key: "lag",
      header: "Lag",
      align: "right",
      render: (s) => humanBytes(s.lag_bytes),
    },
    {
      key: "lags",
      header: "Write / flush / replay",
      align: "right",
      render: (s) =>
        [s.write_lag_seconds, s.flush_lag_seconds, s.replay_lag_seconds]
          .map((v) => humanDuration(v))
          .join(" / "),
    },
  ];

  const slotColumns: Column<ReplicationSlot>[] = [
    { key: "name", header: "Slot", render: (s) => s.slot_name },
    {
      key: "active",
      header: "Active",
      render: (s) => (
        <span className={pillCls(s.active ? "ok" : "warn")}>
          {s.active ? "active" : "inactive"}
        </span>
      ),
    },
    {
      key: "lsn",
      header: "Restart LSN",
      render: (s) => s.restart_lsn ?? "—",
      cellClass: "font-mono text-xs",
    },
    {
      key: "retained",
      header: "Retained WAL",
      align: "right",
      render: (s) => humanBytes(s.retained_bytes),
    },
  ];

  const inRecovery = standbys.data?.in_recovery ?? false;

  return (
    <div className="space-y-6">
      <div>
        <div className="mb-2 flex flex-wrap items-center gap-3">
          <span className={labelCls}>Connected standbys</span>
          {standbys.data && (
            <span className={pillCls(inRecovery ? "warn" : "ok")}>
              {inRecovery ? "this server is a standby" : "this server is a primary"}
            </span>
          )}
        </div>
        <DataTable
          columns={standbyColumns}
          rows={standbys.data?.standbys ?? []}
          rowKey={(s) => s.pid}
          loading={standbys.isLoading}
          error={errorText(standbys.error, "Failed to load replication state.")}
          empty={
            inRecovery
              ? "No cascading standbys stream from this one."
              : "No standbys connected."
          }
        />
      </div>
      <div>
        <div className={`${labelCls} mb-2`}>Replication slots</div>
        <p className="mb-2 text-xs text-white/40">
          An inactive slot keeps retaining WAL forever — the usual cause of a
          pg_wal directory that only grows.
        </p>
        <DataTable
          columns={slotColumns}
          rows={slots.data ?? []}
          rowKey={(s) => s.slot_name}
          loading={slots.isLoading}
          error={errorText(slots.error, "Failed to load replication slots.")}
          empty="No replication slots."
        />
      </div>
    </div>
  );
}

function VacuumTab({ targetId }: { targetId: number }) {
  const progress = useQuery({
    queryKey: ["vacuum-progress", targetId],
    queryFn: () => getVacuumProgress(targetId),
    refetchInterval: REFRESH_MS,
  });
  const needed = useQuery({
    queryKey: ["vacuum-needed", targetId],
    queryFn: () => getVacuumNeeded(targetId),
  });
  const xid = useQuery({
    queryKey: ["xid-age", targetId],
    queryFn: () => getXIDAge(targetId),
  });

  const progressColumns: Column<VacuumProgress>[] = [
    { key: "pid", header: "PID", align: "right", render: (v) => v.pid },
    { key: "relation", header: "Relation", render: (v) => v.relation },
    { key: "db", header: "Database", render: (v) => v.datname ?? "—" },
    { key: "phase", header: "Phase", render: (v) => v.phase },
    {
      key: "progress",
      header: "Scanned",
      align: "right",
      render: (v) =>
        `${percent(v.progress_pct, 0)} (${humanNumber(v.heap_blks_scanned)} / ${humanNumber(v.heap_blks_total)} blks)`,
    },
  ];

  const neededColumns: Column<VacuumNeed>[] = [
    { key: "name", header: "Table", render: (v) => `${v.schema}.${v.name}` },
    {
      key: "dead",
      header: "Dead tuples",
      align: "right",
      render: (v) => humanNumber(v.dead_tuples),
    },
    {
      key: "live",
      header: "Live tuples",
      align: "right",
      render: (v) => humanNumber(v.live_tuples),
    },
    {
      key: "pct",
      header: "Dead %",
      align: "right",
      render: (v) => percent(v.dead_pct),
    },
    {
      key: "last",
      header: "Last (auto)vacuum",
      align: "right",
      render: (v) => timeAgo(v.last_autovacuum ?? v.last_vacuum),
    },
  ];

  const xidColumns: Column<XIDAge>[] = [
    { key: "relation", header: "Relation", render: (x) => x.relation },
    {
      key: "kind",
      header: "Kind",
      render: (x) => (x.relkind === "m" ? "matview" : "table"),
    },
    {
      key: "age",
      header: "XID age",
      align: "right",
      render: (x) => humanNumber(x.xid_age),
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <div className={`${labelCls} mb-2`}>Running vacuums</div>
        <DataTable
          columns={progressColumns}
          rows={progress.data ?? []}
          rowKey={(v) => v.pid}
          loading={progress.isLoading}
          error={errorText(progress.error, "Failed to load vacuum progress.")}
          empty="No VACUUM running right now."
        />
      </div>
      <div>
        <div className={`${labelCls} mb-2`}>Dead tuple backlog</div>
        <DataTable
          columns={neededColumns}
          rows={needed.data ?? []}
          rowKey={(v) => `${v.schema}.${v.name}`}
          loading={needed.isLoading}
          error={errorText(needed.error, "Failed to load the vacuum backlog.")}
          empty="No dead tuples recorded."
        />
      </div>
      <div>
        <div className={`${labelCls} mb-2`}>Wraparound risk</div>
        <p className="mb-2 text-xs text-white/40">
          Frozen-xid age per relation, oldest first. Compare against
          autovacuum_freeze_max_age (Configuration tab); the dashboard health
          score tracks the same ratio.
        </p>
        <DataTable
          columns={xidColumns}
          rows={xid.data ?? []}
          rowKey={(x) => x.relation}
          loading={xid.isLoading}
          error={errorText(xid.error, "Failed to load xid ages.")}
          empty="No relations to report."
        />
      </div>
    </div>
  );
}

function WaitsTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["wait-events", targetId],
    queryFn: () => getWaitEvents(targetId),
    refetchInterval: REFRESH_MS,
  });

  const rows = q.data ?? [];
  const total = rows.reduce((acc, e) => acc + e.count, 0);

  const columns: Column<WaitEvent>[] = [
    { key: "type", header: "Type", render: (e) => e.type },
    { key: "event", header: "Event", render: (e) => e.event },
    {
      key: "count",
      header: "Backends",
      align: "right",
      render: (e) => humanNumber(e.count),
    },
    {
      key: "share",
      header: "Share",
      align: "right",
      render: (e) => (total > 0 ? percent((100 * e.count) / total, 0) : "—"),
    },
  ];

  return (
    <div>
      <p className="mb-3 text-xs text-white/40">
        A point-in-time sample of what waiting backends are waiting on, refreshed
        every {REFRESH_MS / 1000}s. Watch which event dominates rather than any
        single reading.
      </p>
      <DataTable
        columns={columns}
        rows={rows}
        rowKey={(e) => `${e.type}:${e.event}`}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to load wait events.")}
        empty="No backends are waiting."
      />
    </div>
  );
}

function AuditTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["audit", targetId],
    queryFn: () => getAudit(targetId),
  });

  const columns: Column<AuditEntry>[] = [
    { key: "at", header: "When", render: (e) => localTime(e.at) },
    { key: "actor", header: "Who", render: (e) => e.actor },
    {
      key: "action",
      header: "Action",
      render: (e) => <span className="font-mono text-xs">{e.action}</span>,
    },
    {
      key: "detail",
      header: "Detail",
      render: (e) => {
        const parts = Object.entries(e.detail ?? {}).map(
          ([k, v]) => `${k}=${String(v)}`,
        );
        return parts.length > 0 ? (
          <span className="font-mono text-xs">{parts.join(" ")}</span>
        ) : (
          "—"
        );
      },
    },
    {
      key: "result",
      header: "Result",
      render: (e) => (
        <span className={pillCls(e.succeeded ? "ok" : "crit")}>
          {e.succeeded ? "ok" : "failed"}
        </span>
      ),
      title: (e) => e.error ?? "",
    },
  ];

  return (
    <div>
      <p className="mb-3 text-xs text-white/40">
        Every state-changing action this tool performed on the target: cancelled
        queries, terminated backends, discarded query statistics. Read-only
        views are not recorded.
      </p>
      <DataTable
        columns={columns}
        rows={q.data ?? []}
        rowKey={(e) => e.id}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to load the audit trail.")}
        empty="Nothing has been changed on this target."
      />
    </div>
  );
}

function SettingsTab({ targetId }: { targetId: number }) {
  const [onlyNonDefault, setOnlyNonDefault] = useState(false);
  const [filter, setFilter] = useState("");

  const q = useQuery({
    queryKey: ["settings", targetId, onlyNonDefault],
    queryFn: () => getSettings(targetId, onlyNonDefault),
  });

  const needle = filter.trim().toLowerCase();
  const rows = (q.data ?? []).filter(
    (s) =>
      needle === "" ||
      s.name.toLowerCase().includes(needle) ||
      s.category.toLowerCase().includes(needle),
  );

  const columns: Column<Setting>[] = [
    {
      key: "name",
      header: "Parameter",
      render: (s) => (
        <div>
          <div className="font-mono text-xs text-white">{s.name}</div>
          <div className="mt-0.5 text-xs text-white/40">{s.category}</div>
        </div>
      ),
      title: (s) => s.short_desc,
    },
    {
      key: "value",
      header: "Value",
      render: (s) => (
        <span className="font-mono text-xs">
          {s.setting}
          {s.unit ? ` ${s.unit}` : ""}
        </span>
      ),
    },
    {
      key: "default",
      header: "Default",
      render: (s) =>
        !s.non_default ? (
          <span className={pillCls("muted")}>default</span>
        ) : s.boot_val === null ? (
          <span className="text-xs text-white/40">no built-in default</span>
        ) : (
          <span className="font-mono text-xs text-white/50">{s.boot_val}</span>
        ),
    },
    { key: "source", header: "Source", render: (s) => s.source },
    { key: "context", header: "Requires", render: (s) => s.context },
  ];

  return (
    <div>
      <div className={`${cardCls} mb-4 flex flex-wrap items-center gap-4`}>
        <input
          className={`${inputCls} max-w-xs`}
          placeholder="Filter by name or category…"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        />
        <label className="flex items-center gap-2 text-sm text-white/70">
          <input
            type="checkbox"
            checked={onlyNonDefault}
            onChange={(e) => setOnlyNonDefault(e.target.checked)}
          />
          Changed from default only
        </label>
      </div>
      <DataTable
        columns={columns}
        rows={rows}
        rowKey={(s) => s.name}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to load configuration.")}
        empty="No parameters match."
      />
    </div>
  );
}
