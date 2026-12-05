import type { LayoutNode } from "@/api/types";
import { isHidden, type SplitDir } from "@/workspace/layout";

export interface Rect {
  left: number;
  top: number;
  width: number;
  height: number;
}

interface PlacedPane {
  terminalId: number;
  rect: Rect;
}

export interface PlacedDivider {
  path: number[];
  dividerIndex: number;
  dir: SplitDir;
  sizes: number[];
  storedSizes: number[];
  visibleIndices: number[];
  splitRect: Rect;
}

export interface Placement {
  panes: PlacedPane[];
  dividers: PlacedDivider[];
  topDockTerminalIds: number[];
  bottomDockTerminalIds: number[];
}

interface Band {
  top: number;
  bottom: number;
}

export function placeLayout(tree: LayoutNode): Placement {
  const placement: Placement = {
    panes: [],
    dividers: [],
    topDockTerminalIds: [],
    bottomDockTerminalIds: [],
  };
  collectDockSides(tree, { top: 0, bottom: 1 }, placement);
  placeTree(tree, { left: 0, top: 0, width: 100, height: 100 }, [], placement);
  return placement;
}

function collectDockSides(node: LayoutNode, band: Band, placement: Placement): void {
  if (node.type === "pane") {
    if (node.minified) {
      const center = (band.top + band.bottom) / 2;
      (center > 0.5
        ? placement.bottomDockTerminalIds
        : placement.topDockTerminalIds
      ).push(node.terminal_id);
    }
    return;
  }
  if (node.dir === "row") {
    for (const child of node.children) collectDockSides(child, band, placement);
    return;
  }
  const total = node.sizes.reduce((sum, size) => sum + size, 0);
  const span = band.bottom - band.top;
  let cursor = band.top;
  node.children.forEach((child, index) => {
    const fraction = total > 0 ? node.sizes[index] / total : 1 / node.children.length;
    const next = cursor + span * fraction;
    collectDockSides(child, { top: cursor, bottom: next }, placement);
    cursor = next;
  });
}

function placeTree(
  node: LayoutNode,
  rect: Rect,
  path: number[],
  placement: Placement,
): void {
  if (node.type === "pane") {
    if (!node.minified) placement.panes.push({ terminalId: node.terminal_id, rect });
    return;
  }
  const visibleIndices = node.children
    .map((_, index) => index)
    .filter((index) => !isHidden(node.children[index]));
  if (visibleIndices.length === 0) {
    return;
  }
  const visibleTotal = visibleIndices.reduce(
    (sum, index) => sum + node.sizes[index],
    0,
  );
  const fractionOf = (index: number): number =>
    visibleTotal > 0 ? node.sizes[index] / visibleTotal : 1 / visibleIndices.length;
  const sizes = visibleIndices.map(fractionOf);

  const isRow = node.dir === "row";
  let offset = isRow ? rect.left : rect.top;
  let placed = 0;
  node.children.forEach((child, index) => {
    if (isHidden(child)) return;
    const fraction = fractionOf(index);
    const childRect: Rect = isRow
      ? {
          left: offset,
          top: rect.top,
          width: rect.width * fraction,
          height: rect.height,
        }
      : {
          left: rect.left,
          top: offset,
          width: rect.width,
          height: rect.height * fraction,
        };
    if (placed > 0) {
      placement.dividers.push({
        path,
        dividerIndex: placed - 1,
        dir: node.dir,
        sizes,
        storedSizes: node.sizes,
        visibleIndices,
        splitRect: rect,
      });
    }
    placeTree(child, childRect, [...path, index], placement);
    offset += isRow ? rect.width * fraction : rect.height * fraction;
    placed += 1;
  });
}
