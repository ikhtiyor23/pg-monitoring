import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ApiError } from "../lib/api";
import {
  getDatabases,
  getDuplicateIndexes,
  getIndexes,
  getTableBloat,
  getTables,
  getUnusedIndexes,
} from "../lib/pgapi";
import type {
  DatabaseInfo,
  DuplicateIndexGroup,
  IndexInfo,
  TableBloat,
  TableInfo,
} from "../lib/types";
import { humanBytes, humanNumber, percent, timeAgo } from "../lib/format";
import { DataTable } from "../components/DataTable";
import type { Column } from "../components/DataTable";
import {
  NoTargets,
  TargetPicker,
  useSelectedTarget,
} from "../components/TargetPicker";
import { pageTitleCls, tabCls } from "../components/ui";

type TabKey =
  | "databases"
  | "tables"
  | "indexes"
  | "unused"
  | "duplicate"
  | "bloat";

const TABS: { key: TabKey; label: string }[] = [
  { key: "databases", label: "Databases" },
  { key: "tables", label: "Tables" },
  { key: "indexes", label: "Indexes" },
  { key: "unused", label: "Unused indexes" },
  { key: "duplicate", label: "Duplicate indexes" },
  { key: "bloat", label: "Bloat" },
];

export function SchemaPage() {
  const { targetId, targets, targetsQuery, select } = useSelectedTarget();
  const [tab, setTab] = useState<TabKey>("databases");

  if (targetsQuery.isLoading) {
    return <p className="text-white/40">Loading targets…</p>;
  }
  if (targets.length === 0) {
    return (
      <div>
        <h1 className={pageTitleCls}>Schema</h1>
        <div className="mt-6">
          <NoTargets />
        </div>
      </div>
    );
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className={pageTitleCls}>Schema</h1>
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

      {tab !== "databases" && (
        <p className="mt-4 text-xs text-white/40">
          Catalog views are per-database: these rows come from the database in
          the target's connection settings.
        </p>
      )}

      <div className="mt-4">
        {targetId !== null && <TabBody tab={tab} targetId={targetId} />}
      </div>
    </div>
  );
}

function TabBody({ tab, targetId }: { tab: TabKey; targetId: number }) {
  switch (tab) {
    case "databases":
      return <DatabasesTab targetId={targetId} />;
    case "tables":
      return <TablesTab targetId={targetId} />;
    case "indexes":
      return <IndexesTab targetId={targetId} />;
    case "unused":
      return <UnusedTab targetId={targetId} />;
    case "duplicate":
      return <DuplicateTab targetId={targetId} />;
    case "bloat":
      return <BloatTab targetId={targetId} />;
  }
}

// errorText renders an ApiError's message and keeps anything else generic, so a
// backend explanation (e.g. a missing extension) reaches the user verbatim.
function errorText(err: unknown, fallback: string): string | null {
  if (!err) return null;
  return err instanceof ApiError ? err.message : fallback;
}

function DatabasesTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["databases", targetId],
    queryFn: () => getDatabases(targetId),
  });

  const columns: Column<DatabaseInfo>[] = [
    { key: "name", header: "Database", render: (d) => d.datname },
    {
      key: "size",
      header: "Size",
      align: "right",
      render: (d) => humanBytes(d.size_bytes),
    },
  ];

  return (
    <DataTable
      columns={columns}
      rows={q.data ?? []}
      rowKey={(d) => d.datname}
      loading={q.isLoading}
      error={errorText(q.error, "Failed to load databases.")}
      empty="No databases."
    />
  );
}

function TablesTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["tables", targetId],
    queryFn: () => getTables(targetId),
  });

  const columns: Column<TableInfo>[] = [
    {
      key: "name",
      header: "Table",
      render: (t) => `${t.schema}.${t.name}`,
    },
    {
      key: "total",
      header: "Total",
      align: "right",
      render: (t) => humanBytes(t.total_bytes),
    },
    {
      key: "heap",
      header: "Heap",
      align: "right",
      render: (t) => humanBytes(t.table_bytes),
    },
    {
      key: "indexes",
      header: "Indexes",
      align: "right",
      render: (t) => humanBytes(t.indexes_bytes),
    },
    {
      key: "toast",
      header: "TOAST",
      align: "right",
      render: (t) => humanBytes(t.toast_bytes),
    },
    {
      key: "live",
      header: "Live",
      align: "right",
      render: (t) => humanNumber(t.live_tuples),
    },
    {
      key: "dead",
      header: "Dead",
      align: "right",
      render: (t) => humanNumber(t.dead_tuples),
    },
    {
      key: "scans",
      header: "Seq / idx scans",
      align: "right",
      render: (t) => `${humanNumber(t.seq_scan)} / ${humanNumber(t.idx_scan)}`,
    },
    {
      key: "vacuum",
      header: "Last (auto)vacuum",
      align: "right",
      // Autovacuum is the usual actor; fall back to a manual VACUUM.
      render: (t) => timeAgo(t.last_autovacuum ?? t.last_vacuum),
    },
  ];

  return (
    <DataTable
      columns={columns}
      rows={q.data ?? []}
      rowKey={(t) => `${t.schema}.${t.name}`}
      loading={q.isLoading}
      error={errorText(q.error, "Failed to load tables.")}
      empty="No user tables in this database."
    />
  );
}

// indexColumns is shared by the full index list and the unused-index list,
// which return the same shape.
const indexColumns: Column<IndexInfo>[] = [
  { key: "name", header: "Index", render: (i) => `${i.schema}.${i.name}` },
  { key: "table", header: "Table", render: (i) => i.table },
  {
    key: "scans",
    header: "Scans",
    align: "right",
    render: (i) => humanNumber(i.idx_scan),
  },
  {
    key: "size",
    header: "Size",
    align: "right",
    render: (i) => humanBytes(i.size_bytes),
  },
];

function IndexesTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["indexes", targetId],
    queryFn: () => getIndexes(targetId),
  });

  return (
    <DataTable
      columns={indexColumns}
      rows={q.data ?? []}
      rowKey={(i) => `${i.schema}.${i.name}`}
      loading={q.isLoading}
      error={errorText(q.error, "Failed to load indexes.")}
      empty="No user indexes in this database."
    />
  );
}

function UnusedTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["indexes-unused", targetId],
    queryFn: () => getUnusedIndexes(targetId),
  });

  const total = (q.data ?? []).reduce((acc, i) => acc + i.size_bytes, 0);

  return (
    <div>
      <p className="mb-3 text-xs text-white/40">
        Indexes never scanned since the last statistics reset, excluding unique
        and constraint-backing ones. Reclaimable if the counters cover a
        representative period: {humanBytes(total)}.
      </p>
      <DataTable
        columns={indexColumns}
        rows={q.data ?? []}
        rowKey={(i) => `${i.schema}.${i.name}`}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to load unused indexes.")}
        empty="Every index has been scanned at least once."
      />
    </div>
  );
}

function DuplicateTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["indexes-duplicate", targetId],
    queryFn: () => getDuplicateIndexes(targetId),
  });

  const columns: Column<DuplicateIndexGroup>[] = [
    {
      key: "indexes",
      header: "Redundant with each other",
      render: (g) => (
        <ul className="space-y-0.5">
          {g.indexes.map((name) => (
            <li key={name} className="font-mono text-xs">
              {name}
            </li>
          ))}
        </ul>
      ),
    },
    {
      key: "count",
      header: "Count",
      align: "right",
      render: (g) => g.index_count,
    },
    {
      key: "size",
      header: "Combined size",
      align: "right",
      render: (g) => humanBytes(g.total_bytes),
    },
  ];

  return (
    <div>
      <p className="mb-3 text-xs text-white/40">
        Groups of indexes on the same table with identical access method and key
        columns. All but one member of each group is usually droppable.
      </p>
      <DataTable
        columns={columns}
        rows={q.data ?? []}
        rowKey={(g) => g.indexes.join(",")}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to load duplicate indexes.")}
        empty="No duplicate indexes."
      />
    </div>
  );
}

function BloatTab({ targetId }: { targetId: number }) {
  const q = useQuery({
    queryKey: ["bloat", targetId],
    queryFn: () => getTableBloat(targetId),
  });

  const columns: Column<TableBloat>[] = [
    { key: "name", header: "Table", render: (b) => `${b.schema}.${b.name}` },
    {
      key: "real",
      header: "On disk",
      align: "right",
      render: (b) => humanBytes(b.real_bytes),
    },
    {
      key: "bloat",
      header: "Est. bloat",
      align: "right",
      render: (b) => humanBytes(b.bloat_bytes),
    },
    {
      key: "pct",
      header: "Est. bloat %",
      align: "right",
      render: (b) => percent(b.bloat_pct),
    },
  ];

  return (
    <div>
      <p className="mb-3 text-xs text-white/40">
        Statistics-based estimate derived from ANALYZE data — treat it as a
        ranking, not a measurement. Tables never analyzed will look clean.
      </p>
      <DataTable
        columns={columns}
        rows={q.data ?? []}
        rowKey={(b) => `${b.schema}.${b.name}`}
        loading={q.isLoading}
        error={errorText(q.error, "Failed to estimate bloat.")}
        empty="No tables to estimate."
      />
    </div>
  );
}
