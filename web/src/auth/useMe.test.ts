import { describe, expect, it } from "vitest";
import { atLeast } from "./useMe";

describe("atLeast", () => {
  it("orders the roles", () => {
    expect(atLeast("admin", "operator")).toBe(true);
    expect(atLeast("operator", "operator")).toBe(true);
    expect(atLeast("viewer", "operator")).toBe(false);
    expect(atLeast("viewer", "viewer")).toBe(true);
    expect(atLeast("operator", "admin")).toBe(false);
  });

  it("grants nothing while the role is unknown", () => {
    // Before /auth/me resolves there is no role yet. Controls must stay hidden
    // rather than flash into view and then disappear.
    expect(atLeast(undefined, "viewer")).toBe(false);
    expect(atLeast(undefined, "admin")).toBe(false);
  });
});
