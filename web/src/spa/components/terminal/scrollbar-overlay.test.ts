import { describe, expect, it } from "vitest";
import { scrollbarThumb } from "./scrollbar-overlay";

describe("scrollbarThumb", () => {
  it("returns null when there is no scrollback (nothing to scroll)", () => {
    expect(scrollbarThumb(0, 0, 40, 600)).toBeNull();
  });

  it("returns null for a zero-height track (pane not laid out yet)", () => {
    expect(scrollbarThumb(0, 100, 40, 0)).toBeNull();
  });

  it("sits at the bottom of the track at the live output (viewportY 0)", () => {
    const thumb = scrollbarThumb(0, 100, 40, 600);
    expect(thumb).not.toBeNull();
    if (!thumb) return;
    expect(thumb.topPx + thumb.heightPx).toBeCloseTo(600);
  });

  it("sits at the top of the track at the top of history", () => {
    const thumb = scrollbarThumb(100, 100, 40, 600);
    expect(thumb?.topPx).toBeCloseTo(0);
  });

  it("sizes the thumb proportionally to the visible share of the buffer", () => {
    const thumb = scrollbarThumb(0, 160, 40, 600);
    expect(thumb?.heightPx).toBeCloseTo(120);
  });

  it("clamps a deep scrollback's thumb to the minimum grabbable size", () => {
    const thumb = scrollbarThumb(0, 100_000, 40, 600);
    expect(thumb?.heightPx).toBe(20);
  });

  it("never exceeds the track, even for a tiny track", () => {
    const thumb = scrollbarThumb(0, 50, 40, 10);
    expect(thumb?.heightPx).toBe(10);
    expect(thumb?.topPx).toBeCloseTo(0);
  });
});
