import { Outlet, NavLink, useNavigate, useSearchParams } from "react-router-dom";
import { HealthBadge } from "./HealthBadge";
import { setToken } from "../lib/api";
import { useMe } from "../auth/useMe";
import type { Role } from "../lib/types";

const nav: { to: string; label: string; end: boolean; min?: Role }[] = [
  { to: "/", label: "Dashboard", end: true },
  { to: "/queries", label: "Queries", end: false },
  { to: "/schema", label: "Schema", end: false },
  { to: "/sessions", label: "Sessions", end: false },
  { to: "/server", label: "Server", end: false },
  { to: "/targets", label: "Targets", end: false },
  { to: "/system", label: "System", end: false },
  { to: "/users", label: "Users", end: false, min: "admin" },
];

export function Layout() {
  const navigate = useNavigate();
  const { me, can } = useMe();
  // Carry the selected target across pages so switching views keeps context.
  const [params] = useSearchParams();
  const target = params.get("target");
  const suffix = target ? `?target=${target}` : "";

  function logout() {
    setToken(null);
    navigate("/login", { replace: true });
  }

  return (
    <div className="min-h-screen flex">
      <aside className="w-56 shrink-0 border-r border-white/10 p-4 flex flex-col gap-1">
        <div className="text-lg font-semibold mb-4 tracking-tight">
          pg<span className="text-emerald-400">·</span>monitoring
        </div>
        {nav
          .filter((n) => !n.min || can(n.min))
          .map((n) => (
            <NavLink
              key={n.to}
              to={`${n.to}${suffix}`}
              end={n.end}
              className={({ isActive }) =>
                `px-3 py-2 rounded-md text-sm transition-colors ${
                  isActive ? "bg-white/10 text-white" : "text-white/60 hover:bg-white/5"
                }`
              }
            >
              {n.label}
            </NavLink>
          ))}
        <div className="mt-auto pt-4 flex flex-col gap-3">
          <HealthBadge />
          {me && (
            <div className="px-3 text-xs text-white/40">
              {me.email} · {me.role}
            </div>
          )}
          <button
            type="button"
            onClick={logout}
            className="px-3 py-2 rounded-md text-sm text-left text-white/60 transition-colors hover:bg-white/5 hover:text-white"
          >
            Log out
          </button>
        </div>
      </aside>
      <main className="flex-1 p-6 overflow-auto">
        <Outlet />
      </main>
    </div>
  );
}
