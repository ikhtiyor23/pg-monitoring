export function DashboardPage() {
  return (
    <div>
      <h1 className="text-2xl font-semibold tracking-tight">Dashboard</h1>
      <p className="mt-2 text-white/60">
        Live PostgreSQL metrics land here in P2. Scaffold is up and talking to
        the API — check the health indicator in the sidebar.
      </p>

      <div className="mt-6 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {["TPS", "Connections", "Cache hit", "DB size"].map((label) => (
          <div
            key={label}
            className="rounded-lg border border-white/10 bg-white/5 p-4"
          >
            <div className="text-xs uppercase tracking-wide text-white/40">
              {label}
            </div>
            <div className="mt-2 text-2xl font-semibold text-white/30">—</div>
          </div>
        ))}
      </div>
    </div>
  );
}
