import type { TargetStatus } from "../lib/types";

const tone: Record<TargetStatus["status"], string> = {
  up: "bg-emerald-400/10 text-emerald-300 border-emerald-400/30",
  degraded: "bg-amber-400/10 text-amber-300 border-amber-400/30",
  down: "bg-rose-400/10 text-rose-300 border-rose-400/30",
};

const unknownTone = "bg-white/5 text-white/40 border-white/10";

// A one-word reachability badge. The last error rides along as a tooltip so a
// failing target explains itself without costing a row of table width.
export function StatusPill({ status }: { status: TargetStatus | null }) {
  if (!status) {
    return (
      <span
        className={`inline-block rounded-full border px-2 py-0.5 text-xs ${unknownTone}`}
        title="the collector has not attempted this target yet"
      >
        no data
      </span>
    );
  }

  const suffix =
    status.consecutive_failures > 0 ? ` ×${status.consecutive_failures}` : "";

  return (
    <span
      className={`inline-block rounded-full border px-2 py-0.5 text-xs ${tone[status.status]}`}
      title={status.last_error || undefined}
    >
      {status.status}
      {suffix}
    </span>
  );
}
