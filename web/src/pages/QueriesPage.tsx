import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../lib/api";
import { explain, getStatements, resetStatements } from "../lib/pgapi";
import type { Statement } from "../lib/types";
import { humanMillis, humanNumber, truncateQuery } from "../lib/format";
import { handleAuthError } from "../auth/RequireAuth";
import { useMe } from "../auth/useMe";
import { DataTable } from "../components/DataTable";
import type { Column } from "../components/DataTable";
import { Modal } from "../components/Modal";
import {
  NoTargets,
  TargetPicker,
  useSelectedTarget,
} from "../components/TargetPicker";
import {
  btnDanger,
  btnGhost,
  btnPrimary,
  cardCls,
  inputCls,
  labelCls,
  pageTitleCls,
} from "../components/ui";

const LIMITS = [20, 50, 100, 200];

export function QueriesPage() {
  const { targetId, targets, targetsQuery, select } = useSelectedTarget();
  const queryClient = useQueryClient();
  const { can } = useMe();

  const [limit, setLimit] = useState(50);
  const [confirmReset, setConfirmReset] = useState(false);
  const [resetError, setResetError] = useState<string | null>(null);

  // EXPLAIN panel state.
  const [sql, setSql] = useState("");
  const [analyze, setAnalyze] = useState(false);
  const [plan, setPlan] = useState<string | null>(null);
  const [planError, setPlanError] = useState<string | null>(null);

  const statementsQuery = useQuery({
    queryKey: ["statements", targetId, limit],
    queryFn: () => getStatements(targetId!, limit),
    enabled: targetId !== null,
  });

  const resetMutation = useMutation({
    mutationFn: () => resetStatements(targetId!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["statements", targetId] });
      setConfirmReset(false);
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setResetError(err instanceof ApiError ? err.message : "Reset failed.");
    },
  });

  const explainMutation = useMutation({
    mutationFn: () => explain(targetId!, sql, analyze),
    onSuccess: (res) => {
      setPlanError(null);
      setPlan(JSON.stringify(res.plan, null, 2));
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setPlan(null);
      setPlanError(err instanceof ApiError ? err.message : "EXPLAIN failed.");
    },
  });

  if (targetsQuery.isLoading) {
    return <p className="text-white/40">Loading targets…</p>;
  }
  if (targets.length === 0) {
    return (
      <div>
        <h1 className={pageTitleCls}>Queries</h1>
        <div className="mt-6">
          <NoTargets />
        </div>
      </div>
    );
  }

  const columns: Column<Statement>[] = [
    {
      key: "query",
      header: "Query",
      render: (s) => truncateQuery(s.query, 100),
      title: (s) => s.query,
      cellClass: "font-mono text-xs text-white/80",
    },
    { key: "calls", header: "Calls", align: "right", render: (s) => humanNumber(s.calls) },
    {
      key: "total",
      header: "Total time",
      align: "right",
      render: (s) => humanMillis(s.total_exec_ms),
    },
    {
      key: "mean",
      header: "Mean",
      align: "right",
      render: (s) => humanMillis(s.mean_exec_ms),
    },
    { key: "rows", header: "Rows", align: "right", render: (s) => humanNumber(s.rows) },
    {
      key: "hit",
      header: "Buffer hit",
      align: "right",
      // Per-statement buffer hit ratio; blank when the statement did no I/O.
      render: (s) => {
        const total = s.shared_blks_hit + s.shared_blks_read;
        return total > 0 ? `${((100 * s.shared_blks_hit) / total).toFixed(1)}%` : "—";
      },
    },
    {
      key: "actions",
      header: "",
      align: "right",
      render: (s) => (
        <button
          type="button"
          className={btnGhost}
          onClick={() => {
            setSql(s.query);
            setPlan(null);
            setPlanError(null);
          }}
        >
          Explain
        </button>
      ),
    },
  ];

  // pg_stat_statements is optional; say so plainly instead of showing a raw 400.
  const listError =
    statementsQuery.error instanceof ApiError ? statementsQuery.error.message : null;

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className={pageTitleCls}>Queries</h1>
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm">
            <span className="text-white/40">Top</span>
            <select
              className={`${inputCls} w-auto`}
              value={limit}
              onChange={(e) => setLimit(Number(e.target.value))}
            >
              {LIMITS.map((n) => (
                <option key={n} value={n} className="bg-[#0b0e14]">
                  {n}
                </option>
              ))}
            </select>
          </label>
          {can("operator") && (
            <button
              type="button"
              className={btnGhost}
              onClick={() => {
                setResetError(null);
                setConfirmReset(true);
              }}
            >
              Reset stats
            </button>
          )}
          <TargetPicker targets={targets} value={targetId} onChange={select} />
        </div>
      </div>

      <div className="mt-6">
        <DataTable
          columns={columns}
          rows={statementsQuery.data ?? []}
          rowKey={(s, i) => s.queryid ?? i}
          loading={statementsQuery.isLoading}
          error={listError}
          empty="No statements recorded yet."
        />
      </div>

      <div className={`${cardCls} mt-6`}>
        <div className={labelCls}>EXPLAIN</div>
        <p className="mt-1 text-xs text-white/40">
          A single SELECT, WITH, INSERT, UPDATE or DELETE. ANALYZE really runs
          the statement — the backend wraps it in a transaction it always rolls
          back, so writes are discarded.
        </p>
        <textarea
          className={`${inputCls} mt-3 h-32 font-mono text-xs`}
          value={sql}
          onChange={(e) => setSql(e.target.value)}
          placeholder="SELECT * FROM orders WHERE created_at > now() - interval '1 day'"
        />
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm text-white/70">
            <input
              type="checkbox"
              checked={analyze}
              disabled={!can("operator")}
              title={can("operator") ? undefined : "ANALYZE runs the statement on the target and requires the operator role"}
              onChange={(e) => setAnalyze(e.target.checked)}
            />
            ANALYZE (executes the statement)
          </label>
          <button
            type="button"
            className={btnPrimary}
            disabled={!sql.trim() || explainMutation.isPending}
            onClick={() => explainMutation.mutate()}
          >
            {explainMutation.isPending ? "Running…" : "Run EXPLAIN"}
          </button>
        </div>

        {planError && (
          <p className="mt-3 rounded-md border border-rose-500/20 bg-rose-500/10 px-3 py-2 text-sm text-rose-200">
            {planError}
          </p>
        )}
        {plan && (
          <pre className="mt-3 max-h-96 overflow-auto rounded-md border border-white/10 bg-black/40 p-3 font-mono text-xs text-white/80">
            {plan}
          </pre>
        )}
      </div>

      {confirmReset && (
        <Modal
          title="Reset query statistics?"
          onClose={() => setConfirmReset(false)}
          footer={
            <>
              <button
                type="button"
                className={btnGhost}
                onClick={() => setConfirmReset(false)}
              >
                Cancel
              </button>
              <button
                type="button"
                className={btnDanger}
                disabled={resetMutation.isPending}
                onClick={() => resetMutation.mutate()}
              >
                {resetMutation.isPending ? "Resetting…" : "Reset"}
              </button>
            </>
          }
        >
          <p className="text-sm text-white/70">
            This calls{" "}
            <code className="font-mono">pg_stat_statements_reset()</code> on the
            target, discarding all accumulated query statistics. It cannot be
            undone.
          </p>
          {resetError && <p className="mt-3 text-sm text-rose-300">{resetError}</p>}
        </Modal>
      )}
    </div>
  );
}
