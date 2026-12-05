import { describe, expect, it } from "vitest";
import {
  FLING_FRICTION_FRAME_MS,
  FLING_FRICTION_RETAINED_PER_FRAME,
  flingStep,
  linesForDrag,
  type TouchSample,
  velocityFromSamples,
} from "@/hooks/touch-scroll";

const CELL = 20;

describe("linesForDrag", () => {
  it("drags up (negative dy) → scrolls down toward newer output (positive)", () => {
    expect(linesForDrag(-30, CELL)).toBe(1);
  });

  it("drags down (positive dy) → scrolls up into history (negative)", () => {
    expect(linesForDrag(30, CELL)).toBe(-1);
  });

  it("truncates toward zero, so a sub-cell drag scrolls nothing", () => {
    expect(linesForDrag(-19, CELL)).toBe(0);
    expect(linesForDrag(19, CELL)).toBe(0);
  });

  it("reports the cumulative line count from the gesture start", () => {
    expect(linesForDrag(-80, CELL)).toBe(4);
    expect(linesForDrag(-100, CELL)).toBe(5);
  });

  it("scrolls nothing for a zero or degenerate cell height", () => {
    expect(linesForDrag(-100, 0)).toBe(0);
    expect(linesForDrag(-100, -5)).toBe(0);
  });

  it("is flat (no movement) at the gesture origin", () => {
    expect(linesForDrag(0, CELL)).toBe(0);
  });
});

describe("velocityFromSamples", () => {
  it("returns 0 for a lone sample (a tap has no velocity)", () => {
    expect(velocityFromSamples([{ tMs: 0, y: 100 }], 100)).toBe(0);
    expect(velocityFromSamples([], 100)).toBe(0);
  });

  it("is the slope in px/ms, negative for a flick upward", () => {
    const samples: TouchSample[] = [
      { tMs: 0, y: 300 },
      { tMs: 25, y: 250 },
      { tMs: 50, y: 200 },
    ];
    expect(velocityFromSamples(samples, 100)).toBeCloseTo(-2);
  });

  it("ignores samples older than the window (only the tail flicks)", () => {
    const samples: TouchSample[] = [
      { tMs: 0, y: 300 },
      { tMs: 480, y: 290 },
      { tMs: 550, y: 250 },
      { tMs: 600, y: 200 },
    ];
    expect(velocityFromSamples(samples, 100)).toBeCloseTo(-1);
  });

  it("returns 0 when the in-window samples share a timestamp", () => {
    const samples: TouchSample[] = [
      { tMs: 10, y: 200 },
      { tMs: 10, y: 100 },
    ];
    expect(velocityFromSamples(samples, 100)).toBe(0);
  });
});

describe("flingStep", () => {
  it("travels v·dt in the frame and preserves the velocity's sign", () => {
    expect(flingStep(-2, 16).distancePx).toBeCloseTo(-32);
    expect(flingStep(2, 16).distancePx).toBeCloseTo(32);
  });

  it("decays exactly one reference frame's friction over a frame-length step", () => {
    const { velocityPxPerMs } = flingStep(-2, FLING_FRICTION_FRAME_MS);
    expect(velocityPxPerMs).toBeCloseTo(-2 * FLING_FRICTION_RETAINED_PER_FRAME);
  });

  it("decays proportionally more over a longer frame (time-based, not per-call)", () => {
    const half = FLING_FRICTION_FRAME_MS / 2;
    const oneStep = flingStep(-2, FLING_FRICTION_FRAME_MS).velocityPxPerMs;
    const twoSteps = flingStep(
      flingStep(-2, half).velocityPxPerMs,
      half,
    ).velocityPxPerMs;
    expect(twoSteps).toBeCloseTo(oneStep);
  });
});
