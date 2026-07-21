// Metrics data layer for the live dashboard. Wraps the backend metrics
// endpoints and provides the counter -> rate transform the charts need. Types
// mirror the backend contract exactly. Display formatting lives in ./format.

import { api } from "./api";

// One latest reading per (metric, datname) for a target.
export interface Sample {
  time: string;
  target_id: number;
  datname: string;
  metric: string;
  value: number;
}

// A single point in a time series.
export interface Point {
  time: string;
  value: number;
}

export interface SeriesParams {
  metric: string;
  datname?: string;
  from: string; // RFC3339
  to: string; // RFC3339
  step: number; // seconds
}

// GET /api/targets/{id}/latest — latest value per (metric, datname).
export function getLatest(id: number): Promise<Sample[]> {
  return api<Sample[]>(`/targets/${id}/latest`);
}

// GET /api/targets/{id}/metrics — a single metric's time series. Omitting
// datname asks the backend to aggregate (sum) across databases.
export function getSeries(id: number, p: SeriesParams): Promise<Point[]> {
  const q = new URLSearchParams();
  q.set("metric", p.metric);
  if (p.datname) q.set("datname", p.datname);
  q.set("from", p.from);
  q.set("to", p.to);
  q.set("step", String(p.step));
  return api<Point[]>(`/targets/${id}/metrics?${q.toString()}`);
}

// Convert a cumulative counter series into a per-second rate series:
// Δvalue / Δt for each consecutive pair. The first sample is dropped (no
// predecessor) and negative deltas (counter resets) are clamped to 0.
export function rate(points: Point[]): Point[] {
  const out: Point[] = [];
  for (let i = 1; i < points.length; i++) {
    const prev = points[i - 1];
    const cur = points[i];
    const dt =
      (new Date(cur.time).getTime() - new Date(prev.time).getTime()) / 1000;
    if (dt <= 0) continue;
    let d = (cur.value - prev.value) / dt;
    if (d < 0) d = 0; // counter reset
    out.push({ time: cur.time, value: d });
  }
  return out;
}

// Divide two series point-wise by timestamp. Self-metric timings are stored as
// a cumulative count and sum, so the mean over an interval is the ratio of
// their rates -- which is why this exists rather than a stored average.
export function ratio(numerator: Point[], denominator: Point[]): Point[] {
  const byTime = new Map(denominator.map((p) => [p.time, p.value]));
  const out: Point[] = [];
  for (const n of numerator) {
    const d = byTime.get(n.time);
    if (d === undefined || d === 0) continue;
    out.push({ time: n.time, value: n.value / d });
  }
  return out;
}

// Sum the latest samples of a metric across every database. Cluster-wide
// metrics carry an empty datname, so summing is a no-op for them.
export function sumLatest(samples: Sample[], metric: string): number {
  return samples
    .filter((s) => s.metric === metric)
    .reduce((acc, s) => acc + s.value, 0);
}
