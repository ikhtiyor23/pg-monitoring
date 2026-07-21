import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { getLatest, getSeries, rate, sumLatest } from "../lib/metrics";
import type { Point } from "../lib/metrics";
import { getTargetHealth } from "../lib/pgapi";
import type { HealthReport, HealthStatus } from "../lib/types";
import { humanBytes, humanNumber, ratioPercent } from "../lib/format";
import { Chart } from "../components/Chart";
import {
  NoTargets,
  TargetPicker,
  useSelectedTarget,
} from "../components/TargetPicker";
import { cardCls, labelCls, pageTitleCls, pillCls, tabCls } from "../components/ui";

// How often the live views refresh. Close enough to the default scrape interval
// that the dashboard shows fresh data without hammering the API.
const REFRESH_MS = 15_000;

// Selectable history windows: label, span in seconds, and the bucket width to
// ask the backend for (roughly 120 points per window).
const RANGES = [
  { label: "15m", seconds: 900, step: 15 },
  { label: "1h", seconds: 3600, step: 30 },
  { label: "6h", seconds: 21_600, step: 180 },
  { label: "24h", seconds: 86_400, step: 720 },
] as const;

export function DashboardPage() {
  const { targetId, targets, targetsQuery, select } = useSelectedTarget();
  const [rangeIdx, setRangeIdx] = useState(1);
  const range = RANGES[rangeIdx];

  // Recomputed on every render so a refetch pulls a window ending "now".
  const to = new Date();
  const from = new Date(to.getTime() - range.seconds * 1000);
  const rangeParams = {
    from: from.toISOString(),
    to: to.toISOString(),
    step: range.step,
  };

  const latestQuery = useQuery({
    queryKey: ["latest", targetId],
    queryFn: () => getLatest(targetId!),
    enabled: targetId !== null,
    refetchInterval: REFRESH_MS,
  });

  const healthQuery = useQuery({
    queryKey: ["health", targetId],
    queryFn: () => getTargetHealth(targetId!),
    enabled: targetId !== null,
    refetchInterval: REFRESH_MS,
  });

  // One series query per chart. The key carries the range label rather than the
  // timestamps, so a refetch reuses its cache entry instead of creating a new
  // one on every render.
  function useMetricSeries(metric: string) {
    return useQuery({
      queryKey: ["series", targetId, metric, range.label],
      queryFn: () => getSeries(targetId!, { metric, ...rangeParams }),
      enabled: targetId !== null,
      refetchInterval: REFRESH_MS,
    });
  }

  const commits = useMetricSeries("xact_commit");
  const rollbacks = useMetricSeries("xact_rollback");
  const backends = useMetricSeries("numbackends");
  const dbSize = useMetricSeries("db_size");

  const samples = latestQuery.data ?? [];
  const connections = sumLatest(samples, "numbackends");
  const totalSize = sumLatest(samples, "db_size");
  const hits = sumLatest(samples, "blks_hit");
  const reads = sumLatest(samples, "blks_read");
  const cacheHit = hits + reads > 0 ? hits / (hits + reads) : null;

  // Current TPS is the last point of the commit rate series.
  const commitRate = rate(commits.data ?? []);
  const tps = commitRate.length > 0 ? commitRate[commitRate.length - 1].value : null;

  if (targetsQuery.isLoading) {
    return <p className="text-white/40">Loading targets…</p>;
  }
  if (targets.length === 0) {
    return (
      <div>
        <h1 className={pageTitleCls}>Dashboard</h1>
        <div className="mt-6">
          <NoTargets />
        </div>
      </div>
    );
  }

  const noSamples = !latestQuery.isLoading && samples.length === 0;

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className={pageTitleCls}>Dashboard</h1>
        <div className="flex flex-wrap items-center gap-4">
          <div className="flex gap-1">
            {RANGES.map((r, i) => (
              <button
                key={r.label}
                type="button"
                className={tabCls(i === rangeIdx)}
                onClick={() => setRangeIdx(i)}
              >
                {r.label}
              </button>
            ))}
          </div>
          <TargetPicker targets={targets} value={targetId} onChange={select} />
        </div>
      </div>

      {noSamples && (
        <p className="mt-4 rounded-md border border-amber-500/20 bg-amber-500/10 px-4 py-3 text-sm text-amber-200">
          No samples stored for this target yet. Check that it is enabled and
          that the collector can reach it; the first scrape lands within one
          scrape interval.
        </p>
      )}

      <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatTile label="TPS (commits/s)" value={tps === null ? "—" : tps.toFixed(1)} />
        <StatTile label="Connections" value={humanNumber(connections)} />
        <StatTile label="Cache hit" value={ratioPercent(cacheHit, 2)} />
        <StatTile label="Total DB size" value={humanBytes(totalSize)} />
      </div>

      <div className="mt-4">
        <HealthCard report={healthQuery.data} loading={healthQuery.isLoading} />
      </div>

      <div className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-2">
        <ChartCard
          title="Commits / s"
          points={commitRate}
          loading={commits.isLoading}
          format={(v) => v.toFixed(1)}
        />
        <ChartCard
          title="Rollbacks / s"
          points={rate(rollbacks.data ?? [])}
          loading={rollbacks.isLoading}
          format={(v) => v.toFixed(2)}
          color="#fb7185"
        />
        <ChartCard
          title="Connections"
          points={backends.data ?? []}
          loading={backends.isLoading}
          format={(v) => v.toFixed(0)}
          color="#60a5fa"
        />
        <ChartCard
          title="Database size"
          points={dbSize.data ?? []}
          loading={dbSize.isLoading}
          format={humanBytes}
          color="#c084fc"
        />
      </div>
    </div>
  );
}

function StatTile({ label, value }: { label: string; value: string }) {
  return (
    <div className={cardCls}>
      <div className={labelCls}>{label}</div>
      <div className="mt-2 text-2xl font-semibold tabular-nums">{value}</div>
    </div>
  );
}

function ChartCard({
  title,
  points,
  loading,
  format,
  color,
}: {
  title: string;
  points: Point[];
  loading: boolean;
  format: (v: number) => string;
  color?: string;
}) {
  return (
    <div className={cardCls}>
      <div className={labelCls}>{title}</div>
      <div className="mt-3">
        {loading ? (
          <div className="h-[180px] animate-pulse rounded bg-white/5" />
        ) : points.length === 0 ? (
          <div className="flex h-[180px] items-center justify-center text-sm text-white/30">
            No data in this window
          </div>
        ) : (
          <Chart points={points} format={format} color={color} />
        )}
      </div>
    </div>
  );
}

// blocked_backends reports a count; every other check reports a 0-1 ratio.
function checkValue(name: string, value: number): string {
  return name === "blocked_backends" ? humanNumber(value) : ratioPercent(value);
}

function HealthCard({
  report,
  loading,
}: {
  report: HealthReport | undefined;
  loading: boolean;
}) {
  if (loading) {
    return <div className={`${cardCls} h-28 animate-pulse`} />;
  }
  if (!report) {
    return (
      <div className={cardCls}>
        <div className={labelCls}>Health</div>
        <p className="mt-2 text-sm text-white/40">Unavailable for this target.</p>
      </div>
    );
  }

  const scoreColor: Record<HealthStatus, string> = {
    ok: "text-emerald-300",
    warn: "text-amber-300",
    crit: "text-rose-300",
  };

  return (
    <div className={cardCls}>
      <div className="flex flex-wrap items-center gap-6">
        <div>
          <div className={labelCls}>Health score</div>
          <div
            className={`mt-1 text-4xl font-semibold tabular-nums ${scoreColor[report.status]}`}
          >
            {report.score}
          </div>
        </div>
        <div className="flex flex-1 flex-wrap gap-2">
          {report.checks.map((c) => (
            <div
              key={c.name}
              title={c.message}
              className="rounded-md border border-white/10 px-3 py-2"
            >
              <div className="text-xs text-white/40">{c.name}</div>
              <div className="mt-1 flex items-center gap-2">
                <span className={pillCls(c.status)}>{c.status}</span>
                <span className="text-sm tabular-nums text-white/70">
                  {checkValue(c.name, c.value)}
                </span>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
