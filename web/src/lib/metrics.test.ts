import { describe, expect, it } from "vitest";
import { ratio } from "./metrics";

describe("ratio", () => {
  it("divides matching timestamps", () => {
    const num = [
      { time: "2026-07-21T12:00:00Z", value: 100 },
      { time: "2026-07-21T12:01:00Z", value: 250 },
    ];
    const den = [
      { time: "2026-07-21T12:00:00Z", value: 4 },
      { time: "2026-07-21T12:01:00Z", value: 5 },
    ];
    expect(ratio(num, den)).toEqual([
      { time: "2026-07-21T12:00:00Z", value: 25 },
      { time: "2026-07-21T12:01:00Z", value: 50 },
    ]);
  });

  it("drops points whose denominator is zero", () => {
    const num = [{ time: "2026-07-21T12:00:00Z", value: 100 }];
    const den = [{ time: "2026-07-21T12:00:00Z", value: 0 }];
    expect(ratio(num, den)).toEqual([]);
  });

  it("drops points with no matching timestamp", () => {
    const num = [{ time: "2026-07-21T12:00:00Z", value: 100 }];
    const den = [{ time: "2026-07-21T12:05:00Z", value: 2 }];
    expect(ratio(num, den)).toEqual([]);
  });
});
