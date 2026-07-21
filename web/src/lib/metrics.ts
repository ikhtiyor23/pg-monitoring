// Metrics data layer for the live dashboard. Wraps the backend metrics
// endpoints and provides the small transforms the UI needs (counter -> rate,
// byte formatting). Types mirror the backend contract exactly.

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

// Human-readable byte size, e.g. 1536 -> "1.5 KB".
export function humanBytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  const digits = i === 0 || v >= 100 ? 0 : v >= 10 ? 1 : 2;
  return `${v.toFixed(digits)} ${units[i]}`;
}
