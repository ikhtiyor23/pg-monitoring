import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../lib/api";
import type { Target, TestResult } from "../lib/types";
import { handleAuthError } from "../auth/RequireAuth";
import { Modal } from "../components/Modal";

interface TargetForm {
  name: string;
  host: string;
  port: number;
  dbname: string;
  username: string;
  password: string;
  sslmode: string;
  scrape_interval_sec: number;
  enabled: boolean;
}

const emptyForm: TargetForm = {
  name: "",
  host: "",
  port: 5432,
  dbname: "",
  username: "",
  password: "",
  sslmode: "prefer",
  scrape_interval_sec: 15,
  enabled: true,
};

const inputCls =
  "w-full rounded-md border border-white/10 bg-black/30 px-3 py-2 text-sm text-white outline-none focus:border-emerald-400/60";
const labelCls = "text-xs uppercase tracking-wide text-white/40";
const btnPrimary =
  "rounded-md bg-emerald-500 px-3 py-1.5 text-sm font-medium text-black transition-colors hover:bg-emerald-400 disabled:opacity-50";
const btnGhost =
  "rounded-md border border-white/10 px-3 py-1.5 text-sm text-white/70 transition-colors hover:bg-white/5";
const btnDanger =
  "rounded-md bg-rose-500 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-rose-400 disabled:opacity-50";

export function TargetsPage() {
  const queryClient = useQueryClient();

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<Target | null>(null); // null = create
  const [form, setForm] = useState<TargetForm>(emptyForm);
  const [formError, setFormError] = useState<string | null>(null);
  const [modalTest, setModalTest] = useState<TestResult | null>(null);
  const [modalTesting, setModalTesting] = useState(false);

  const [confirmDelete, setConfirmDelete] = useState<Target | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  // Per-row inline test state, keyed by target id.
  const [rowTest, setRowTest] = useState<Record<number, TestResult | null>>({});
  const [rowTesting, setRowTesting] = useState<Record<number, boolean>>({});

  const targetsQuery = useQuery({
    queryKey: ["targets"],
    queryFn: () => api<Target[]>("/targets"),
    retry: (_count, err) => !(err instanceof ApiError && err.status === 401),
  });

  if (targetsQuery.isError) handleAuthError(targetsQuery.error);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm);
    setFormError(null);
    setModalTest(null);
    setModalOpen(true);
  }

  function openEdit(t: Target) {
    setEditing(t);
    setForm({
      name: t.name,
      host: t.host,
      port: t.port,
      dbname: t.dbname,
      username: t.username,
      password: "", // blank = keep existing
      sslmode: t.sslmode,
      scrape_interval_sec: t.scrape_interval_sec,
      enabled: t.enabled,
    });
    setFormError(null);
    setModalTest(null);
    setModalOpen(true);
  }

  function closeModal() {
    setModalOpen(false);
    setModalTest(null);
  }

  const saveMutation = useMutation({
    mutationFn: async (payload: TargetForm) => {
      // On edit, omit an empty password so the backend keeps the existing one.
      const body: Record<string, unknown> = { ...payload };
      if (editing && !payload.password) delete body.password;
      if (editing) {
        return api<Target>(`/targets/${editing.id}`, {
          method: "PUT",
          body: JSON.stringify(body),
        });
      }
      return api<Target>("/targets", {
        method: "POST",
        body: JSON.stringify(body),
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["targets"] });
      closeModal();
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setFormError(err instanceof ApiError ? err.message : "Failed to save target.");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) =>
      api<void>(`/targets/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["targets"] });
      setConfirmDelete(null);
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      // Surface delete failure in the confirm modal.
      setDeleteError(err instanceof ApiError ? err.message : "Failed to delete.");
    },
  });

  function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError(null);
    saveMutation.mutate(form);
  }

  async function testRow(t: Target) {
    setRowTesting((s) => ({ ...s, [t.id]: true }));
    setRowTest((s) => ({ ...s, [t.id]: null }));
    try {
      const res = await api<TestResult>(`/targets/${t.id}/test`, {
        method: "POST",
      });
      setRowTest((s) => ({ ...s, [t.id]: res }));
    } catch (err) {
      if (handleAuthError(err)) return;
      setRowTest((s) => ({
        ...s,
        [t.id]: { ok: false, error: err instanceof ApiError ? err.message : "Test failed" },
      }));
    } finally {
      setRowTesting((s) => ({ ...s, [t.id]: false }));
    }
  }

  async function testForm() {
    setModalTesting(true);
    setModalTest(null);
    try {
      const res = await api<TestResult>("/targets/test", {
        method: "POST",
        body: JSON.stringify(form),
      });
      setModalTest(res);
    } catch (err) {
      if (handleAuthError(err)) return;
      setModalTest({
        ok: false,
        error: err instanceof ApiError ? err.message : "Test failed",
      });
    } finally {
      setModalTesting(false);
    }
  }

  const targets = targetsQuery.data ?? [];

  return (
    <div>
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">Targets</h1>
        <button type="button" className={btnPrimary} onClick={openCreate}>
          + Add target
        </button>
      </div>

      <div className="mt-6 overflow-x-auto rounded-lg border border-white/10">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-white/10 text-left text-xs uppercase tracking-wide text-white/40">
              <th className="px-4 py-3 font-medium">Name</th>
              <th className="px-4 py-3 font-medium">Host:Port</th>
              <th className="px-4 py-3 font-medium">Database</th>
              <th className="px-4 py-3 font-medium">User</th>
              <th className="px-4 py-3 font-medium">SSL</th>
              <th className="px-4 py-3 font-medium">Interval</th>
              <th className="px-4 py-3 font-medium">Enabled</th>
              <th className="px-4 py-3 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody>
            {targetsQuery.isLoading && (
              <tr>
                <td colSpan={8} className="px-4 py-8 text-center text-white/40">
                  Loading…
                </td>
              </tr>
            )}
            {!targetsQuery.isLoading && targets.length === 0 && (
              <tr>
                <td colSpan={8} className="px-4 py-8 text-center text-white/40">
                  No targets yet. Add one to start monitoring.
                </td>
              </tr>
            )}
            {targets.map((t) => {
              const test = rowTest[t.id];
              return (
                <tr key={t.id} className="border-b border-white/5 last:border-0">
                  <td className="px-4 py-3 font-medium text-white">{t.name}</td>
                  <td className="px-4 py-3 text-white/70">
                    {t.host}:{t.port}
                  </td>
                  <td className="px-4 py-3 text-white/70">{t.dbname}</td>
                  <td className="px-4 py-3 text-white/70">{t.username}</td>
                  <td className="px-4 py-3 text-white/70">{t.sslmode}</td>
                  <td className="px-4 py-3 text-white/70">{t.scrape_interval_sec}s</td>
                  <td className="px-4 py-3">
                    <span
                      className={`inline-block rounded-full px-2 py-0.5 text-xs ${
                        t.enabled
                          ? "bg-emerald-500/15 text-emerald-300"
                          : "bg-white/10 text-white/50"
                      }`}
                    >
                      {t.enabled ? "enabled" : "disabled"}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-col items-end gap-1">
                      <div className="flex justify-end gap-2">
                        <button
                          type="button"
                          className={btnGhost}
                          onClick={() => testRow(t)}
                          disabled={rowTesting[t.id]}
                        >
                          {rowTesting[t.id] ? (
                            <span className="inline-flex items-center gap-1">
                              <Spinner /> Testing…
                            </span>
                          ) : (
                            "Test"
                          )}
                        </button>
                        <button
                          type="button"
                          className={btnGhost}
                          onClick={() => openEdit(t)}
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          className={btnGhost}
                          onClick={() => {
                            setDeleteError(null);
                            setConfirmDelete(t);
                          }}
                        >
                          Delete
                        </button>
                      </div>
                      {test && (
                        <div
                          className={`text-xs ${
                            test.ok ? "text-emerald-300" : "text-rose-300"
                          }`}
                        >
                          {test.ok
                            ? `OK${test.server_version ? ` — ${test.server_version}` : ""}`
                            : test.error || "Connection failed"}
                        </div>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {modalOpen && (
        <Modal
          wide
          title={editing ? `Edit target — ${editing.name}` : "Add target"}
          onClose={closeModal}
          footer={
            <>
              <button
                type="button"
                className={btnGhost}
                onClick={testForm}
                disabled={modalTesting}
              >
                {modalTesting ? (
                  <span className="inline-flex items-center gap-1">
                    <Spinner /> Testing…
                  </span>
                ) : (
                  "Test connection"
                )}
              </button>
              <button type="button" className={btnGhost} onClick={closeModal}>
                Cancel
              </button>
              <button
                type="submit"
                form="target-form"
                className={btnPrimary}
                disabled={saveMutation.isPending}
              >
                {saveMutation.isPending ? "Saving…" : "Save"}
              </button>
            </>
          }
        >
          <form id="target-form" onSubmit={onSubmit} className="grid grid-cols-2 gap-3">
            <label className="col-span-2 flex flex-col gap-1.5">
              <span className={labelCls}>Name</span>
              <input
                className={inputCls}
                required
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>Host</span>
              <input
                className={inputCls}
                required
                value={form.host}
                onChange={(e) => setForm({ ...form, host: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>Port</span>
              <input
                className={inputCls}
                type="number"
                required
                value={form.port}
                onChange={(e) =>
                  setForm({ ...form, port: Number(e.target.value) })
                }
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>Database</span>
              <input
                className={inputCls}
                required
                value={form.dbname}
                onChange={(e) => setForm({ ...form, dbname: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>Username</span>
              <input
                className={inputCls}
                required
                value={form.username}
                onChange={(e) => setForm({ ...form, username: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>
                Password{editing ? " (blank = keep)" : ""}
              </span>
              <input
                className={inputCls}
                type="password"
                autoComplete="new-password"
                placeholder={editing ? "••••••••" : ""}
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>SSL mode</span>
              <select
                className={inputCls}
                value={form.sslmode}
                onChange={(e) => setForm({ ...form, sslmode: e.target.value })}
              >
                <option value="disable">disable</option>
                <option value="prefer">prefer</option>
                <option value="require">require</option>
              </select>
            </label>
            <label className="flex flex-col gap-1.5">
              <span className={labelCls}>Scrape interval (s)</span>
              <input
                className={inputCls}
                type="number"
                required
                min={1}
                value={form.scrape_interval_sec}
                onChange={(e) =>
                  setForm({
                    ...form,
                    scrape_interval_sec: Number(e.target.value),
                  })
                }
              />
            </label>
            <label className="col-span-2 flex items-center gap-2">
              <input
                type="checkbox"
                className="h-4 w-4 accent-emerald-500"
                checked={form.enabled}
                onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
              />
              <span className="text-sm text-white/70">Enabled</span>
            </label>

            {modalTest && (
              <div
                className={`col-span-2 rounded-md border px-3 py-2 text-sm ${
                  modalTest.ok
                    ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
                    : "border-rose-500/30 bg-rose-500/10 text-rose-300"
                }`}
              >
                {modalTest.ok
                  ? `Connected${modalTest.server_version ? ` — ${modalTest.server_version}` : ""}`
                  : modalTest.error || "Connection failed"}
              </div>
            )}
            {formError && (
              <div className="col-span-2 rounded-md border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
                {formError}
              </div>
            )}
          </form>
        </Modal>
      )}

      {confirmDelete && (
        <Modal
          title="Delete target"
          onClose={() => setConfirmDelete(null)}
          footer={
            <>
              <button
                type="button"
                className={btnGhost}
                onClick={() => setConfirmDelete(null)}
              >
                Cancel
              </button>
              <button
                type="button"
                className={btnDanger}
                onClick={() => deleteMutation.mutate(confirmDelete.id)}
                disabled={deleteMutation.isPending}
              >
                {deleteMutation.isPending ? "Deleting…" : "Delete"}
              </button>
            </>
          }
        >
          <p className="text-sm text-white/70">
            Delete target{" "}
            <span className="font-medium text-white">{confirmDelete.name}</span>{" "}
            ({confirmDelete.host}:{confirmDelete.port})? This cannot be undone.
          </p>
          {deleteError && (
            <div className="mt-3 rounded-md border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
              {deleteError}
            </div>
          )}
        </Modal>
      )}
    </div>
  );
}

function Spinner() {
  return (
    <svg
      className="h-3.5 w-3.5 animate-spin"
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <circle
        className="opacity-25"
        cx="12"
        cy="12"
        r="10"
        stroke="currentColor"
        strokeWidth="4"
      />
      <path
        className="opacity-75"
        fill="currentColor"
        d="M4 12a8 8 0 018-8v4a4 4 0 00-4 4H4z"
      />
    </svg>
  );
}
