import { describe, expect, it } from "vitest";
import type { LayoutNode } from "@/api/types";
import {
  closePane,
  expandVisibleSizes,
  isHidden,
  minimizeOthers,
  paneIds,
  resizeSplit,
  splitPane,
  toggleMinified,
  visiblePaneIds,
} from "@/workspace/layout";

const pane = (id: number, minified = false): LayoutNode => ({
  type: "pane",
  terminal_id: id,
  minified,
});
const docked = (id: number): LayoutNode => pane(id, true);
const row = (...children: LayoutNode[]): LayoutNode => ({
  type: "split",
  dir: "row",
  sizes: children.map(() => 1 / children.length),
  children,
});

describe("paneIds", () => {
  it("lists a single pane", () => {
    expect(paneIds(pane(7))).toEqual([7]);
  });

  it("lists leaves in order, depth-first", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "row",
      sizes: [0.5, 0.5],
      children: [pane(1), row(pane(2), pane(3))],
    };
    expect(paneIds(tree)).toEqual([1, 2, 3]);
  });
});

describe("splitPane", () => {
  it("replaces the target pane with a two-child split of old + new", () => {
    const result = splitPane(pane(1), 1, "row", 2);
    expect(result).toEqual({
      type: "split",
      dir: "row",
      sizes: [0.5, 0.5],
      children: [pane(1), pane(2)],
    });
  });

  it("splits deep, leaving siblings untouched", () => {
    const tree = row(pane(1), pane(2));
    const result = splitPane(tree, 2, "col", 3);
    expect(paneIds(result)).toEqual([1, 2, 3]);
    if (result.type !== "split") throw new Error("expected split");
    expect(result.children[0]).toEqual(pane(1));
    expect(result.children[1]).toMatchObject({ type: "split", dir: "col" });
  });

  it("does not mutate the input tree", () => {
    const tree = row(pane(1), pane(2));
    const snapshot = structuredClone(tree);
    splitPane(tree, 1, "row", 9);
    expect(tree).toEqual(snapshot);
  });
});

describe("closePane", () => {
  it("removes a leaf and collapses the split to its survivor", () => {
    const result = closePane(row(pane(1), pane(2)), 2);
    expect(result).toEqual(pane(1));
  });

  it("returns null when the last remaining pane is closed", () => {
    expect(closePane(pane(1), 1)).toBeNull();
  });

  it("keeps a split with three children as a split", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "row",
      sizes: [0.2, 0.3, 0.5],
      children: [pane(1), pane(2), pane(3)],
    };
    const result = closePane(tree, 2);
    if (result === null || result.type !== "split") throw new Error("expected split");
    expect(paneIds(result)).toEqual([1, 3]);
    expect(result.sizes.reduce((a, b) => a + b, 0)).toBeCloseTo(1);
  });

  it("collapses recursively through nested splits", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "row",
      sizes: [0.5, 0.5],
      children: [pane(1), row(pane(2), pane(3))],
    };
    const result = closePane(tree, 3);
    if (result === null) throw new Error("expected a surviving tree");
    expect(paneIds(result)).toEqual([1, 2]);
  });
});

describe("toggleMinified", () => {
  it("flips the flag on the addressed pane only", () => {
    const tree = row(pane(1), pane(2));
    const result = toggleMinified(tree, 2);
    if (result.type !== "split") throw new Error("expected split");
    expect(result.children[0]).toEqual(pane(1));
    expect(result.children[1]).toEqual(docked(2));
  });

  it("restores a docked pane to its original slot, structure untouched", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "row",
      sizes: [0.3, 0.7],
      children: [pane(1), row(pane(2), pane(3))],
    };
    expect(toggleMinified(toggleMinified(tree, 3), 3)).toEqual(tree);
  });

  it("leaves the tree unchanged for an unknown id", () => {
    const tree = row(pane(1), pane(2));
    expect(toggleMinified(tree, 99)).toEqual(tree);
  });

  it("does not mutate the input tree", () => {
    const tree = row(pane(1), pane(2));
    const snapshot = structuredClone(tree);
    toggleMinified(tree, 1);
    expect(tree).toEqual(snapshot);
  });

  it("keeps a minified pane in paneIds but out of visiblePaneIds", () => {
    const tree = row(pane(1), docked(2), pane(3));
    expect(paneIds(tree)).toEqual([1, 2, 3]);
    expect(visiblePaneIds(tree)).toEqual([1, 3]);
  });

  it("reports no visible panes when every pane is minified", () => {
    const tree = row(docked(1), row(docked(2), docked(3)));
    expect(visiblePaneIds(tree)).toEqual([]);
  });

  it("survives closing a minified pane", () => {
    const result = closePane(row(pane(1), docked(2)), 2);
    expect(result).toEqual(pane(1));
  });
});

describe("isHidden", () => {
  it("is true for a minified pane and false for a visible one", () => {
    expect(isHidden(docked(1))).toBe(true);
    expect(isHidden(pane(1))).toBe(false);
  });

  it("is true for a split whose children are all minified, recursively", () => {
    expect(isHidden(row(docked(1), row(docked(2), docked(3))))).toBe(true);
  });

  it("is false for a split with one visible child left", () => {
    expect(isHidden(row(docked(1), row(docked(2), pane(3))))).toBe(false);
  });
});

describe("expandVisibleSizes", () => {
  it("is the identity when every child is visible", () => {
    expect(expandVisibleSizes([0.3, 0.7], [0, 1], [0.4, 0.6])).toEqual([0.4, 0.6]);
  });

  it("leaves a hidden child's stored size alone and scales the rest into its slice", () => {
    const next = expandVisibleSizes([0.25, 0.5, 0.25], [0, 2], [0.25, 0.75]);
    expect(next[1]).toBe(0.5);
    expect(next[0]).toBeCloseTo(0.125);
    expect(next[2]).toBeCloseTo(0.375);
    expect(next.reduce((a, b) => a + b, 0)).toBeCloseTo(1);
  });

  it("does not mutate the stored sizes", () => {
    const stored = [0.5, 0.5];
    expandVisibleSizes(stored, [0, 1], [0.2, 0.8]);
    expect(stored).toEqual([0.5, 0.5]);
  });
});

describe("resizeSplit", () => {
  it("sets sizes on the root split", () => {
    const result = resizeSplit(row(pane(1), pane(2)), [], [0.7, 0.3]);
    if (result.type !== "split") throw new Error("expected split");
    expect(result.sizes).toEqual([0.7, 0.3]);
  });

  it("sets sizes on a nested split addressed by path", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "row",
      sizes: [0.5, 0.5],
      children: [pane(1), row(pane(2), pane(3))],
    };
    const result = resizeSplit(tree, [1], [0.8, 0.2]);
    if (result.type !== "split") throw new Error("expected split");
    const nested = result.children[1];
    if (nested.type !== "split") throw new Error("expected nested split");
    expect(nested.sizes).toEqual([0.8, 0.2]);
    expect(result.sizes).toEqual([0.5, 0.5]);
  });
});

describe("minimizeOthers", () => {
  it("keeps nested split positions and proportions when restoring other Terminals", () => {
    const tree: LayoutNode = {
      type: "split",
      dir: "col",
      sizes: [0.3, 0.7],
      children: [
        pane(1),
        {
          type: "split",
          dir: "row",
          sizes: [0.6, 0.4],
          children: [docked(2), pane(3)],
        },
      ],
    };
    const selected = minimizeOthers(tree, 2);
    expect(visiblePaneIds(selected)).toEqual([2]);
    expect(paneIds(selected)).toEqual([1, 2, 3]);
    const restored = toggleMinified(toggleMinified(toggleMinified(selected, 1), 3), 2);
    expect(restored).toEqual(tree);
    expect(minimizeOthers(selected, 2)).toBe(selected);
  });

  it("handles a single Terminal and an all-minimized Session", () => {
    const single = pane(7);
    expect(minimizeOthers(single, 7)).toBe(single);
    expect(visiblePaneIds(minimizeOthers(row(docked(7), docked(8)), 8))).toEqual([8]);
  });
});
