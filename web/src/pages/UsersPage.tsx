import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../lib/api";
import { createUser, deleteUser, listUsers, updateUser } from "../lib/pgapi";
import type { AppUser, Role } from "../lib/types";
import { handleAuthError } from "../auth/RequireAuth";
import { useMe } from "../auth/useMe";
import { DataTable, type Column } from "../components/DataTable";
import { Modal } from "../components/Modal";
import {
  btnDanger,
  btnGhost,
  btnPrimary,
  cardCls,
  inputCls,
  labelCls,
  pageTitleCls,
  pillCls,
} from "../components/ui";
import { localTime } from "../lib/format";

const roles: Role[] = ["viewer", "operator", "admin"];

// Role colouring: admin is the one worth spotting in a long list.
const roleTone = (r: Role) => (r === "admin" ? "warn" : r === "operator" ? "ok" : "muted");

export function UsersPage() {
  const qc = useQueryClient();
  const { me, can } = useMe();
  const users = useQuery({ queryKey: ["users"], queryFn: listUsers, enabled: can("admin") });

  // null = the form is closed. A row = edit that user. "new" = create.
  const [editing, setEditing] = useState<AppUser | "new" | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<AppUser | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Role>("viewer");
  const [formError, setFormError] = useState<string | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  function openCreate() {
    setEmail("");
    setPassword("");
    setRole("viewer");
    setFormError(null);
    setEditing("new");
  }

  function openEdit(u: AppUser) {
    setEmail(u.email);
    setPassword("");
    setRole(u.role);
    setFormError(null);
    setEditing(u);
  }

  const save = useMutation({
    mutationFn: () =>
      editing === "new"
        ? createUser(email, password, role).then(() => undefined)
        : updateUser((editing as AppUser).id, role, password || undefined),
    onSuccess: () => {
      setEditing(null);
      void qc.invalidateQueries({ queryKey: ["users"] });
      // The signed-in user may have just changed their own role.
      void qc.invalidateQueries({ queryKey: ["me"] });
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setFormError(err instanceof ApiError ? err.message : "Could not save.");
    },
  });

  const remove = useMutation({
    mutationFn: () => deleteUser(confirmDelete!.id),
    onSuccess: () => {
      setConfirmDelete(null);
      void qc.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err) => {
      if (handleAuthError(err)) return;
      setDeleteError(err instanceof ApiError ? err.message : "Could not delete.");
    },
  });

  // The nav hides the Users entry from non-admins, but the route itself has no guard.
  // Direct access (typed URL, bookmark, history) should not expose the UI.
  if (!me) {
    // Still loading user identity; show nothing to avoid flashing the page in and out.
    return null;
  }

  if (!can("admin")) {
    // User is signed in but not an admin; show a denial message.
    return (
      <div className="flex items-center justify-center min-h-screen">
        <div className={cardCls}>
          <h1 className={pageTitleCls}>Admins only</h1>
          <p className="text-sm text-white/70 mt-2">User management is limited to administrators.</p>
        </div>
      </div>
    );
  }

  const columns: Column<AppUser>[] = [
    { key: "email", header: "Email", render: (u) => u.email },
    {
      key: "role",
      header: "Role",
      render: (u) => <span className={pillCls(roleTone(u.role))}>{u.role}</span>,
    },
    { key: "created", header: "Created", render: (u) => localTime(u.created_at) },
    {
      key: "actions",
      header: "",
      align: "right",
      render: (u) => (
        <div className="flex justify-end gap-2">
          <button type="button" className={btnGhost} onClick={() => openEdit(u)}>
            Edit
          </button>
          <button
            type="button"
            className={btnDanger}
            onClick={() => {
              setDeleteError(null);
              setConfirmDelete(u);
            }}
          >
            Delete
          </button>
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center justify-between">
        <h1 className={pageTitleCls}>Users</h1>
        <button type="button" className={btnPrimary} onClick={openCreate}>
          + Add user
        </button>
      </div>

      <DataTable
        columns={columns}
        rows={users.data ?? []}
        rowKey={(u) => u.id}
        loading={users.isLoading}
        error={users.error ? "Could not load users." : null}
        empty="No users yet."
      />

      {editing && (
        <Modal
          title={editing === "new" ? "Add user" : `Edit ${(editing as AppUser).email}`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <button type="button" className={btnGhost} onClick={() => setEditing(null)}>
                Cancel
              </button>
              <button
                type="button"
                className={btnPrimary}
                disabled={save.isPending}
                onClick={() => save.mutate()}
              >
                {save.isPending ? "Saving…" : "Save"}
              </button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            {editing === "new" && (
              <div>
                <label className={labelCls} htmlFor="user-email">
                  Email
                </label>
                <input
                  id="user-email"
                  className={inputCls}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                />
              </div>
            )}
            <div>
              <label className={labelCls} htmlFor="user-password">
                {editing === "new" ? "Password" : "New password (leave blank to keep)"}
              </label>
              <input
                id="user-password"
                type="password"
                className={inputCls}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            <div>
              <label className={labelCls} htmlFor="user-role">
                Role
              </label>
              <select
                id="user-role"
                className={inputCls}
                value={role}
                onChange={(e) => setRole(e.target.value as Role)}
              >
                {roles.map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </select>
            </div>
            {formError && <p className="text-sm text-rose-300">{formError}</p>}
          </div>
        </Modal>
      )}

      {confirmDelete && (
        <Modal
          title="Delete user?"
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
                disabled={remove.isPending}
                onClick={() => remove.mutate()}
              >
                {remove.isPending ? "Deleting…" : "Delete"}
              </button>
            </>
          }
        >
          <p className="text-sm text-white/70">
            {confirmDelete.email} will lose access immediately, including any token
            they are already holding.
          </p>
          {deleteError && <p className="mt-3 text-sm text-rose-300">{deleteError}</p>}
        </Modal>
      )}
    </div>
  );
}
