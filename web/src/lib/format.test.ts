import { describe, it, expect } from "vitest";
import {
  humanBytes,
  humanNumber,
  humanDuration,
  humanMillis,
  percent,
  ratioPercent,
  timeAgo,
  truncateQuery,
} from "./format";

describe("humanBytes", () => {
  it("scales through the units", () => {
    expect(humanBytes(512)).toBe("512 B");
    expect(humanBytes(1536)).toBe("1.50 KB");
    expect(humanBytes(1024 * 1024 * 5)).toBe("5.00 MB");
    expect(humanBytes(1024 ** 4)).toBe("1.00 TB");
  });

  it("drops decimals for large values in a unit", () => {
    expect(humanBytes(1024 * 500)).toBe("500 KB");
  });

  it("renders zero and nullish input", () => {
    expect(humanBytes(0)).toBe("0 B");
    expect(humanBytes(null)).toBe("—");
    expect(humanBytes(undefined)).toBe("—");
  });
});

describe("humanNumber", () => {
  it("shows small counts exactly", () => {
    expect(humanNumber(0)).toBe("0");
    expect(humanNumber(999)).toBe("999");
  });

  it("compacts large counts", () => {
    expect(humanNumber(1234)).toBe("1.23K");
    expect(humanNumber(1_234_567)).toBe("1.23M");
    expect(humanNumber(45_600_000_000)).toBe("45.6B");
  });

  it("handles negatives and nullish input", () => {
    expect(humanNumber(-1500)).toBe("-1.50K");
    expect(humanNumber(null)).toBe("—");
  });
});

describe("humanDuration", () => {
  it("picks the coarsest useful unit", () => {
    expect(humanDuration(0.4)).toBe("400ms");
    expect(humanDuration(12)).toBe("12.0s");
    expect(humanDuration(130)).toBe("2m 10s");
    expect(humanDuration(7400)).toBe("2h 3m");
    expect(humanDuration(90000)).toBe("1d 1h");
  });

  it("handles zero, negatives and nullish input", () => {
    expect(humanDuration(0)).toBe("0ms");
    expect(humanDuration(-12)).toBe("-12.0s");
    expect(humanDuration(null)).toBe("—");
  });
});

describe("humanMillis", () => {
  it("converts from milliseconds", () => {
    expect(humanMillis(400)).toBe("400ms");
    expect(humanMillis(12_000)).toBe("12.0s");
    expect(humanMillis(null)).toBe("—");
  });
});

describe("percent helpers", () => {
  it("formats a 0-100 value", () => {
    expect(percent(42.567)).toBe("42.6%");
    expect(percent(42.567, 0)).toBe("43%");
    expect(percent(null)).toBe("—");
  });

  it("formats a 0-1 ratio", () => {
    expect(ratioPercent(0.9912, 2)).toBe("99.12%");
    expect(ratioPercent(null)).toBe("—");
  });
});

describe("timeAgo", () => {
  const now = Date.parse("2026-07-21T12:00:00Z");

  it("renders an age", () => {
    expect(timeAgo("2026-07-21T11:58:00Z", now)).toBe("2m 0s ago");
  });

  it("treats very recent and future timestamps as now", () => {
    expect(timeAgo("2026-07-21T11:59:58Z", now)).toBe("just now");
    expect(timeAgo("2026-07-21T12:05:00Z", now)).toBe("just now");
  });

  it("handles nullish and unparseable input", () => {
    expect(timeAgo(null, now)).toBe("—");
    expect(timeAgo("not a date", now)).toBe("—");
  });
});

describe("truncateQuery", () => {
  it("collapses whitespace", () => {
    expect(truncateQuery("SELECT\n  1,\n  2")).toBe("SELECT 1, 2");
  });

  it("caps length with an ellipsis", () => {
    const long = "SELECT ".repeat(40);
    const out = truncateQuery(long, 20);
    expect(out).toHaveLength(20);
    expect(out.endsWith("…")).toBe(true);
  });

  it("handles nullish input", () => {
    expect(truncateQuery(null)).toBe("—");
  });
});
