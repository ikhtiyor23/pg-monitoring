// Display formatting shared by every page. Everything here is pure so it can be
// unit tested without rendering, and every function accepts null/undefined so
// callers can pass a nullable API field straight through.

const EMPTY = "—";

// Human-readable byte size, e.g. 1536 -> "1.5 KB".
export function humanBytes(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return EMPTY;
  if (n <= 0) return "0 B";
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

// Compact count, e.g. 1234567 -> "1.23M". Values below 1000 are shown exactly,
// because a raw count of "42" is more useful than "42.0".
export function humanNumber(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return EMPTY;
  const abs = Math.abs(n);
  if (abs < 1000) return String(n);

  const units = [
    { limit: 1e12, suffix: "T" },
    { limit: 1e9, suffix: "B" },
    { limit: 1e6, suffix: "M" },
    { limit: 1e3, suffix: "K" },
  ];
  for (const u of units) {
    if (abs >= u.limit) {
      const v = n / u.limit;
      return `${v.toFixed(Math.abs(v) >= 100 ? 0 : Math.abs(v) >= 10 ? 1 : 2)}${u.suffix}`;
    }
  }
  return String(n);
}

// Duration given in seconds, rendered at the coarsest useful unit:
// 0.4 -> "400ms", 12 -> "12.0s", 130 -> "2m 10s", 7400 -> "2h 3m".
export function humanDuration(seconds: number | null | undefined): string {
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds)) {
    return EMPTY;
  }
  const sign = seconds < 0 ? "-" : "";
  const s = Math.abs(seconds);

  if (s < 1) return `${sign}${Math.round(s * 1000)}ms`;
  if (s < 60) return `${sign}${s.toFixed(1)}s`;
  if (s < 3600) {
    const m = Math.floor(s / 60);
    return `${sign}${m}m ${Math.round(s - m * 60)}s`;
  }
  if (s < 86400) {
    const h = Math.floor(s / 3600);
    return `${sign}${h}h ${Math.floor((s - h * 3600) / 60)}m`;
  }
  const d = Math.floor(s / 86400);
  return `${sign}${d}d ${Math.floor((s - d * 86400) / 3600)}h`;
}

// Milliseconds convenience wrapper, for the pg_stat_statements columns.
export function humanMillis(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) return EMPTY;
  return humanDuration(ms / 1000);
}

// Percentage from a 0-100 value (what the API already sends for *_pct).
export function percent(v: number | null | undefined, digits = 1): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return EMPTY;
  return `${v.toFixed(digits)}%`;
}

// Percentage from a 0-1 ratio (what the health checks send).
export function ratioPercent(v: number | null | undefined, digits = 1): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return EMPTY;
  return percent(v * 100, digits);
}

// Relative age of an ISO timestamp, e.g. "3m ago". Future timestamps (clock
// skew between the target and the browser) render as "just now" rather than a
// negative age.
export function timeAgo(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return EMPTY;
  const t = new Date(iso).getTime();
  if (!Number.isFinite(t)) return EMPTY;

  const seconds = (now - t) / 1000;
  if (seconds < 0) return "just now";
  if (seconds < 5) return "just now";
  return `${humanDuration(seconds)} ago`;
}

// Local wall-clock rendering of an ISO timestamp, for columns where the exact
// moment matters more than its age.
export function localTime(iso: string | null | undefined): string {
  if (!iso) return EMPTY;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return EMPTY;
  return d.toLocaleString();
}

// Collapse a SQL statement onto one line and cap its length, for table cells.
// The full text stays available via a title attribute at the call site.
export function truncateQuery(q: string | null | undefined, max = 120): string {
  if (!q) return EMPTY;
  const flat = q.replace(/\s+/g, " ").trim();
  if (flat.length <= max) return flat;
  return `${flat.slice(0, max - 1)}…`;
}
