import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../lib/api";
import { cancelBackend, getBlocking, getSessions, terminateBackend } from "../lib/pgapi";
import type { BlockNode, Session, SignalResult } from "../lib/types";
import { humanDuration, truncateQuery } from "../lib/format";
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
  cardCls,
  labelCls,
  pageTitleCls,
  pillCls,
} from "../components/ui";

// Sessions and lock waits change by the second, so this page polls faster than
// the metric views.
const REFRESH_MS = 5_000;

// The pending destructive action, held while the confirm dialog is open.
interface PendingSignal {
  pid: number;
  action: "cancel" | "terminate";
}

export function SessionsPage() {
  const { targetId, targets, targetsQuery, select } = useSelectedTarget();
  const queryClient = useQueryClient();
  const { can } = useMe();

  const [pending, setPending] = useState<PendingSignal | null>(null);
  const [signalError, setSignalError] = useState<string | null>(null);
  const [lastResult, setLastResult] = useState<
    (SignalResult & { action: string }) | null
  >(null);

  const sessionsQuery = useQuery({
    queryKey: ["sessions", targetId],
    queryFn: () => getSessions(targetId!),
    enabled: targetId !== null,
    refetchInterval: REFRESH_MS,
  });

  const blockingQuery = useQuery({
    queryKey: ["blocking", targetId],
    queryFn: () => getBlocking(targetId!),
    enabled: targetId !== null,
    refetchInterval: REFRESH_MS,
  });

  const signalMutation = useMutation({
    mutationFn: ({ pid, action }: PendingSignal) =>
      action === "cancel"
        ? cancelBackend(targetId!, pid)
        : terminateBackend(targetId!, pid),
    onSuccess: (res, vars) => {
      setLastResult({ ...res, action: vars.action });
      setPending(null);
      queryClient.invalidateQueries({ queryKey: ["sessions", targetId] });
      queryClient.invalidateQueries({ queryKey: ["blocking", targetId] });
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setSignalError(
        err instanceof ApiError
          ? err.message
          : "Failed to signal the backend. The target role may lack permission.",
      );
    },
  });

  if (targetsQuery.isLoading) {
    return <p className="text-white/40">Loading targets…</p>;
  }
  if (targets.length === 0) {
    return (
      <div>
        <h1 className={pageTitleCls}>Sessions</h1>
        <div className="mt-6">
          <NoTargets />
        </div>
      </div>
    );
  }

  function askSignal(pid: number, action: "cancel" | "terminate") {
    setSignalError(null);
    setLastResult(null);
    setPending({ pid, action });
  }

  const columns: Column<Session>[] = [
    { key: "pid", header: "PID", align: "right", render: (s) => s.pid },
    {
      key: "state",
      header: "State",
      render: (s) => (
        <span className={pillCls(s.state === "active" ? "ok" : "muted")}>
          {s.state ?? s.backend_type}
        </span>
      ),
    },
    {
      key: "duration",
      header: "Running",
      align: "right",
      render: (s) => humanDuration(s.duration_seconds),
    },
    {
      key: "who",
      header: "User @ database",
      render: (s) => `${s.usename ?? "—"} @ ${s.datname ?? "—"}`,
    },
    {
      key: "client",
      header: "Client",
      render: (s) => s.client_addr ?? s.application_name ?? "—",
      title: (s) => s.application_name,
    },
    {
      key: "wait",
      header: "Wait",
      render: (s) =>
        s.wait_event_type ? `${s.wait_event_type}: ${s.wait_event}` : "—",
    },
    {
      key: "query",
      header: "Query",
      render: (s) => truncateQuery(s.query, 80),
      title: (s) => s.query,
      cellClass: "font-mono text-xs text-white/80",
    },
    {
      key: "actions",
      header: "",
      align: "right",
      render: (s) =>
        can("operator") && (
          <div className="flex justify-end gap-2">
            <button
              type="button"
              className={btnGhost}
              onClick={() => askSignal(s.pid, "cancel")}
            >
              Cancel
            </button>
            <button
              type="button"
              className={btnGhost}
              onClick={() => askSignal(s.pid, "terminate")}
            >
              Terminate
            </button>
          </div>
        ),
    },
  ];

  const blocking = blockingQuery.data;
  const hasBlocking = (blocking?.roots.length ?? 0) > 0;

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className={pageTitleCls}>Sessions</h1>
        <TargetPicker targets={targets} value={targetId} onChange={select} />
      </div>

      {lastResult && (
        <p
          className={`mt-4 rounded-md border px-4 py-3 text-sm ${
            lastResult.signaled
              ? "border-emerald-500/20 bg-emerald-500/10 text-emerald-200"
              : "border-amber-500/20 bg-amber-500/10 text-amber-200"
          }`}
        >
          {lastResult.signaled
            ? `Sent ${lastResult.action} to backend ${lastResult.pid}.`
            : `Backend ${lastResult.pid} was already gone — nothing to ${lastResult.action}.`}
        </p>
      )}

      <div className={`${cardCls} mt-6`}>
        <div className={labelCls}>Lock waits</div>
        {blockingQuery.isLoading ? (
          <p className="mt-2 text-sm text-white/40">Loading…</p>
        ) : !hasBlocking ? (
          <p className="mt-2 text-sm text-white/40">
            Nothing is waiting on a lock.
          </p>
        ) : (
          <ul className="mt-3 space-y-3">
            {blocking!.roots.map((n) => (
              <BlockTree
                key={n.pid}
                node={n}
                depth={0}
                onSignal={askSignal}
                canSignal={can("operator")}
              />
            ))}
          </ul>
        )}
      </div>

      <div className="mt-6">
        <DataTable
          columns={columns}
          rows={sessionsQuery.data ?? []}
          rowKey={(s) => s.pid}
          loading={sessionsQuery.isLoading}
          error={
            sessionsQuery.error instanceof ApiError
              ? sessionsQuery.error.message
              : null
          }
          empty="No active sessions."
        />
      </div>

      {pending && (
        <Modal
          title={
            pending.action === "cancel"
              ? `Cancel the query on backend ${pending.pid}?`
              : `Terminate backend ${pending.pid}?`
          }
          onClose={() => setPending(null)}
          footer={
            <>
              <button
                type="button"
                className={btnGhost}
                onClick={() => setPending(null)}
              >
                Keep it
              </button>
              <button
                type="button"
                className={btnDanger}
                disabled={signalMutation.isPending}
                onClick={() => signalMutation.mutate(pending)}
              >
                {signalMutation.isPending
                  ? "Sending…"
                  : pending.action === "cancel"
                    ? "Cancel query"
                    : "Terminate"}
              </button>
            </>
          }
        >
          <p className="text-sm text-white/70">
            {pending.action === "cancel" ? (
              <>
                This aborts the statement the backend is running. Its session
                and open transaction stay alive, so an idle-in-transaction
                backend will keep holding its locks.
              </>
            ) : (
              <>
                This disconnects the backend and rolls back its open
                transaction. Any work in flight is lost, and the client sees a
                dropped connection.
              </>
            )}
          </p>
          {signalError && <p className="mt-3 text-sm text-rose-300">{signalError}</p>}
        </Modal>
      )}
    </div>
  );
}

// BlockTree renders one blocker and, recursively, everything waiting on it.
// canSignal is passed down rather than calling useMe() here, since this
// component recurses and the role does not change between levels.
function BlockTree({
  node,
  depth,
  onSignal,
  canSignal,
}: {
  node: BlockNode;
  depth: number;
  onSignal: (pid: number, action: "cancel" | "terminate") => void;
  canSignal: boolean;
}) {
  return (
    <li style={{ marginLeft: depth * 20 }}>
      <div className="flex flex-wrap items-center gap-2">
        <span className={pillCls(depth === 0 ? "crit" : "warn")}>
          {depth === 0 ? "blocker" : "waiting"} · pid {node.pid}
        </span>
        <code
          className="font-mono text-xs text-white/70"
          title={node.query}
        >
          {truncateQuery(node.query, 90)}
        </code>
        {depth === 0 && canSignal && (
          <button
            type="button"
            className={btnGhost}
            onClick={() => onSignal(node.pid, "terminate")}
          >
            Terminate blocker
          </button>
        )}
      </div>
      {node.waited_by.length > 0 && (
        <ul className="mt-2 space-y-2 border-l border-white/10 pl-3">
          {node.waited_by.map((child) => (
            <BlockTree
              key={child.pid}
              node={child}
              depth={depth + 1}
              onSignal={onSignal}
              canSignal={canSignal}
            />
          ))}
        </ul>
      )}
    </li>
  );
}
