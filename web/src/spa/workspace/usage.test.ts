import { describe, expect, it } from "vitest";
import { relativeReset } from "@/workspace/usage";

describe("relativeReset", () => {
  it("spells hours and minutes", () => {
    const resets = new Date(Date.now() + 2 * 3600_000 + 5 * 60_000).toISOString();
    expect(relativeReset(resets)).toBe("in 2h 5m");
  });

  it("drops the hour part under an hour", () => {
    const resets = new Date(Date.now() + 5 * 60_000).toISOString();
    expect(relativeReset(resets)).toBe("in 5m");
  });

  it("reads a passed reset as due now", () => {
    const resets = new Date(Date.now() - 60_000).toISOString();
    expect(relativeReset(resets)).toBe("now");
  });
});
