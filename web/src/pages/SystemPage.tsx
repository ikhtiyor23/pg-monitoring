import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Chart } from "../components/Chart";
import { getSeries, rate, ratio } from "../lib/metrics";
import { handleAuthError } from "../auth/RequireAuth";

// The application writes its own metrics into the same hypertable it writes
// target metrics into, under the reserved target id 0. Nothing here is a
// special case in the backend -- it is the ordinary metric read path.
const SELF_TARGET = 0;

const WINDOW_MINUTES = 60;
const STEP_SECONDS = 60;

// Self-metrics carry their producing process in the datname column, because
// both binaries report identically named runtime gauges and would otherwise
// collapse into one series.
type Component = "api" | "collector";

function useSelfSeries(metric: string, component: Component) {
  const to = new Date();
  const from = new Date(to.getTime() - WINDOW_MINUTES * 60_000);
  return useQuery({
    queryKey: ["self", metric, component, WINDOW_MINUTES],
    queryFn: () =>
      getSeries(SELF_TARGET, {
        metric,
        datname: component,
        from: from.toISOString(),
        to: to.toISOString(),
        step: STEP_SECONDS,
      }),
    refetchInterval: 30_000,
  });
}

function Panel({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="rounded-lg border border-white/10 p-4">
      <h2 className="mb-3 text-sm font-medium text-white/70">{title}</h2>
      {children}
    </section>
  );
}

export function SystemPage() {
  const scrapes = useSelfSeries("pgmon_collector_scrapes_total", "collector");
  const errors = useSelfSeries("pgmon_collector_scrape_errors_total", "collector");
  const samples = useSelfSeries("pgmon_collector_samples_written_total", "collector");
  const durCount = useSelfSeries("pgmon_collector_scrape_duration_count", "collector");
  const durSum = useSelfSeries("pgmon_collector_scrape_duration_sum_ms", "collector");
  const targetsUp = useSelfSeries("pgmon_collector_targets_up", "collector");
  const requests = useSelfSeries("pgmon_api_requests_total", "api");
  const apiErrors = useSelfSeries("pgmon_api_request_errors_total", "api");
  const collectorGoroutines = useSelfSeries("pgmon_goroutines", "collector");
  const apiGoroutines = useSelfSeries("pgmon_goroutines", "api");
  const collectorHeap = useSelfSeries("pgmon_heap_bytes", "collector");
  const apiHeap = useSelfSeries("pgmon_heap_bytes", "api");

  for (const q of [
    scrapes,
    errors,
    samples,
    durCount,
    durSum,
    targetsUp,
    requests,
    apiErrors,
    collectorGoroutines,
    apiGoroutines,
    collectorHeap,
    apiHeap,
  ]) {
    if (q.isError) handleAuthError(q.error);
  }

  const toMB = (points: { time: string; value: number }[]) =>
    points.map((p) => ({ time: p.time, value: p.value / 1_048_576 }));

  const meanScrapeMs = ratio(rate(durSum.data ?? []), rate(durCount.data ?? []));

  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-xl font-semibold tracking-tight">System</h1>
        <p className="text-sm text-white/50">
          pg-monitoring monitoring itself. Last {WINDOW_MINUTES} minutes.
        </p>
      </header>

      <h2 className="pt-2 text-sm font-semibold uppercase tracking-wide text-white/40">
        Collector
      </h2>
      <div className="grid gap-4 md:grid-cols-2">
        <Panel title="Scrapes / sec">
          <Chart points={rate(scrapes.data ?? [])} format={(v) => v.toFixed(2)} />
        </Panel>
        <Panel title="Scrape errors / sec">
          <Chart points={rate(errors.data ?? [])} color="#fb7185" format={(v) => v.toFixed(2)} />
        </Panel>
        <Panel title="Mean scrape duration (ms)">
          <Chart points={meanScrapeMs} color="#facc15" format={(v) => v.toFixed(1)} />
        </Panel>
        <Panel title="Samples written / sec">
          <Chart points={rate(samples.data ?? [])} format={(v) => v.toFixed(1)} />
        </Panel>
        <Panel title="Targets being scraped">
          <Chart points={targetsUp.data ?? []} color="#34d399" format={(v) => v.toFixed(0)} />
        </Panel>
        <Panel title="Goroutines">
          <Chart
            points={collectorGoroutines.data ?? []}
            color="#c084fc"
            format={(v) => v.toFixed(0)}
          />
        </Panel>
        <Panel title="Heap (MB)">
          <Chart points={toMB(collectorHeap.data ?? [])} color="#2dd4bf" format={(v) => v.toFixed(1)} />
        </Panel>
      </div>

      <h2 className="pt-2 text-sm font-semibold uppercase tracking-wide text-white/40">API</h2>
      <div className="grid gap-4 md:grid-cols-2">
        <Panel title="Requests / sec">
          <Chart points={rate(requests.data ?? [])} color="#60a5fa" format={(v) => v.toFixed(2)} />
        </Panel>
        <Panel title="Server errors / sec">
          <Chart points={rate(apiErrors.data ?? [])} color="#fb7185" format={(v) => v.toFixed(2)} />
        </Panel>
        <Panel title="Goroutines">
          <Chart points={apiGoroutines.data ?? []} color="#c084fc" format={(v) => v.toFixed(0)} />
        </Panel>
        <Panel title="Heap (MB)">
          <Chart points={toMB(apiHeap.data ?? [])} color="#2dd4bf" format={(v) => v.toFixed(1)} />
        </Panel>
      </div>
    </div>
  );
}
