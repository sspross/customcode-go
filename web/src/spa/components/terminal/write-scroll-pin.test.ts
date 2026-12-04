import { describe, expect, it } from "vitest";
import { pinScrollLines } from "./write-scroll-pin";

describe("pinScrollLines", () => {
  it("compensates growth by scrolling up the same number of lines", () => {
    expect(pinScrollLines(100, 103)).toBe(-3);
  });

  it("is a no-op when the write grew nothing (e.g. a cursor-only update)", () => {
    expect(pinScrollLines(100, 100)).toBe(0);
  });

  it("is a no-op at a capped scrollback, where length stops growing", () => {
    expect(pinScrollLines(5000, 5000)).toBe(0);
  });

  it("never scrolls down: a shrink (which a plain write never causes) yields 0", () => {
    expect(pinScrollLines(100, 90)).toBe(0);
  });

  it("pins from an empty scrollback (fresh buffer after a reset/replay)", () => {
    expect(pinScrollLines(0, 42)).toBe(-42);
  });
});
