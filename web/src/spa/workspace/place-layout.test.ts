import { describe, expect, it } from "vitest";
import type { LayoutNode } from "@/api/types";
import { placeLayout } from "@/workspace/place-layout";

const pane = (id: number, minified = false): LayoutNode => ({
  type: "pane",
  terminal_id: id,
  minified,
});
const docked = (id: number): LayoutNode => pane(id, true);
const split = (
  dir: "row" | "col",
  sizes: number[],
  ...children: LayoutNode[]
): LayoutNode => ({ type: "split", dir, sizes, children });
const evenRow = (...children: LayoutNode[]): LayoutNode =>
  split(
    "row",
    children.map(() => 1 / children.length),
    ...children,
  );

function rects(tree: LayoutNode): Record<number, number[]> {
  const out: Record<number, number[]> = {};
  for (const { terminalId, rect } of placeLayout(tree).panes) {
    out[terminalId] = [rect.left, rect.top, rect.width, rect.height];
  }
  return out;
}

describe("placeLayout without minified panes", () => {
  it("gives a lone pane the whole container", () => {
    expect(rects(pane(1))).toEqual({ 1: [0, 0, 100, 100] });
    expect(placeLayout(pane(1)).dividers).toHaveLength(0);
  });

  it("lays a row out side by side at its stored sizes", () => {
    expect(rects(split("row", [0.25, 0.75], pane(1), pane(2)))).toEqual({
      1: [0, 0, 25, 100],
      2: [25, 0, 75, 100],
    });
  });

  it("stacks a col and compounds nested rects", () => {
    const tree = split("col", [0.5, 0.5], pane(1), evenRow(pane(2), pane(3)));
    expect(rects(tree)).toEqual({
      1: [0, 0, 100, 100 / 2],
      2: [0, 50, 50, 50],
      3: [50, 50, 50, 50],
    });
  });

  it("emits one divider per seam, addressed by the split's path", () => {
    const tree = split("col", [0.5, 0.5], pane(1), evenRow(pane(2), pane(3)));
    const { dividers } = placeLayout(tree);
    expect(dividers).toHaveLength(2);
    expect(dividers.map((d) => [d.path, d.dividerIndex, d.dir])).toEqual([
      [[], 0, "col"],
      [[1], 0, "row"],
    ]);
  });
});

describe("placeLayout with minified panes", () => {
  it("docks a minified pane and gives its sibling the whole split", () => {
    const placement = placeLayout(split("row", [0.25, 0.75], docked(1), pane(2)));
    expect(placement.topDockTerminalIds).toEqual([1]);
    expect(placement.bottomDockTerminalIds).toEqual([]);
    expect(placement.panes).toEqual([
      { terminalId: 2, rect: { left: 0, top: 0, width: 100, height: 100 } },
    ]);
  });

  it("renormalizes the survivors over the space a docked pane gave up", () => {
    const placed = rects(split("row", [0.2, 0.2, 0.6], docked(1), pane(2), pane(3)));
    expect(placed[2][0]).toBeCloseTo(0);
    expect(placed[2][2]).toBeCloseTo(25);
    expect(placed[3][0]).toBeCloseTo(25);
    expect(placed[3][2]).toBeCloseTo(75);
    expect(placed[2][2] + placed[3][2]).toBeCloseTo(100);
  });

  it("drops the divider that would have sat against a docked pane", () => {
    const tree = evenRow(pane(1), docked(2), pane(3));
    const { dividers } = placeLayout(tree);
    expect(dividers).toHaveLength(1);
    expect(dividers[0].dividerIndex).toBe(0);
    expect(dividers[0].sizes).toEqual([0.5, 0.5]);
    expect(dividers[0].storedSizes).toHaveLength(3);
    expect(dividers[0].visibleIndices).toEqual([0, 2]);
  });

  it("leaves no divider at all when only one child stays visible", () => {
    expect(placeLayout(evenRow(docked(1), pane(2), docked(3))).dividers).toHaveLength(
      0,
    );
  });

  it("skips a split whose children are all minified, in its parent too", () => {
    const tree = split("col", [0.5, 0.5], pane(1), evenRow(docked(2), docked(3)));
    const placement = placeLayout(tree);
    expect(placement.panes).toEqual([
      { terminalId: 1, rect: { left: 0, top: 0, width: 100, height: 100 } },
    ]);
    expect(placement.dividers).toHaveLength(0);
    expect(placement.topDockTerminalIds).toEqual([]);
    expect(placement.bottomDockTerminalIds).toEqual([2, 3]);
  });

  it("lists docked panes in tree order, however they are nested", () => {
    const tree = evenRow(docked(1), evenRow(pane(2), docked(3)), docked(4));
    expect(placeLayout(tree).topDockTerminalIds).toEqual([1, 3, 4]);
    expect(placeLayout(tree).bottomDockTerminalIds).toEqual([]);
  });

  it("renders as nothing but the dock when every pane is minified", () => {
    const tree = evenRow(docked(1), evenRow(docked(2), docked(3)));
    const placement = placeLayout(tree);
    expect(placement.panes).toEqual([]);
    expect(placement.dividers).toEqual([]);
    expect(placement.topDockTerminalIds).toEqual([1, 2, 3]);
    expect(placement.bottomDockTerminalIds).toEqual([]);
  });

  it("docks the sole pane of a single-pane Session", () => {
    const placement = placeLayout(docked(7));
    expect(placement.panes).toEqual([]);
    expect(placement.topDockTerminalIds).toEqual([7]);
    expect(placement.bottomDockTerminalIds).toEqual([]);
  });

  it("falls back to equal shares when the visible children's sizes are degenerate", () => {
    const tree = split("row", [1, 0, 0], docked(1), pane(2), pane(3));
    expect(rects(tree)).toEqual({ 2: [0, 0, 50, 100], 3: [50, 0, 50, 100] });
  });
});

describe("placeLayout dock side follows vertical position", () => {
  it("docks the lower pane of a stacked split to the bottom (the user example)", () => {
    const placement = placeLayout(split("col", [0.5, 0.5], pane(1), docked(2)));
    expect(placement.bottomDockTerminalIds).toEqual([2]);
    expect(placement.topDockTerminalIds).toEqual([]);
    expect(placement.panes).toEqual([
      { terminalId: 1, rect: { left: 0, top: 0, width: 100, height: 100 } },
    ]);
  });

  it("docks the upper pane of a stacked split to the top (the user example)", () => {
    const placement = placeLayout(split("col", [0.5, 0.5], docked(1), pane(2)));
    expect(placement.topDockTerminalIds).toEqual([1]);
    expect(placement.bottomDockTerminalIds).toEqual([]);
    expect(placement.panes).toEqual([
      { terminalId: 2, rect: { left: 0, top: 0, width: 100, height: 100 } },
    ]);
  });

  it("splits a fully-minified col across both strips by position", () => {
    const placement = placeLayout(split("col", [0.5, 0.5], docked(1), docked(2)));
    expect(placement.topDockTerminalIds).toEqual([1]);
    expect(placement.bottomDockTerminalIds).toEqual([2]);
    expect(placement.panes).toEqual([]);
    expect(placement.dividers).toEqual([]);
  });

  it("pins center-over-structure: an uneven col routes by band, not child index", () => {
    const placement = placeLayout(
      split("col", [0.6, 0.2, 0.2], pane(1), docked(2), pane(3)),
    );
    expect(placement.bottomDockTerminalIds).toEqual([2]);
    expect(placement.topDockTerminalIds).toEqual([]);
  });

  it("sends an exact-0.5 center up (tie goes top)", () => {
    const placement = placeLayout(
      split("col", [1 / 3, 1 / 3, 1 / 3], pane(1), docked(2), pane(3)),
    );
    expect(placement.topDockTerminalIds).toEqual([2]);
    expect(placement.bottomDockTerminalIds).toEqual([]);
  });

  it("passes the band through a row nested in a bottom col unchanged", () => {
    const placement = placeLayout(
      split("col", [0.5, 0.5], pane(1), split("row", [0.5, 0.5], docked(2), pane(3))),
    );
    expect(placement.bottomDockTerminalIds).toEqual([2]);
    expect(placement.topDockTerminalIds).toEqual([]);
  });
});
