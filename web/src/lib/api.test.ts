import { describe, it, expect, beforeEach } from "vitest";
import { getToken, setToken } from "./api";

describe("token storage", () => {
  beforeEach(() => localStorage.clear());

  it("returns null when unset", () => {
    expect(getToken()).toBeNull();
  });

  it("round-trips a token", () => {
    setToken("abc.def.ghi");
    expect(getToken()).toBe("abc.def.ghi");
  });

  it("clears on null", () => {
    setToken("x");
    setToken(null);
    expect(getToken()).toBeNull();
  });
});
