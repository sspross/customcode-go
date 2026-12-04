import type { LayoutNode, PaneNode, SplitNode } from "@/api/types";

export type SplitDir = SplitNode["dir"];

export function paneIds(node: LayoutNode): number[] {
  if (node.type === "pane") return [node.terminal_id];
  return node.children.flatMap(paneIds);
}

export function visiblePaneIds(node: LayoutNode): number[] {
  if (node.type === "pane") return node.minified ? [] : [node.terminal_id];
  return node.children.flatMap(visiblePaneIds);
}

export function toggleMinified(tree: LayoutNode, terminalId: number): LayoutNode {
  return transformPanes(tree, (leaf) =>
    leaf.terminal_id === terminalId ? { ...leaf, minified: !leaf.minified } : leaf,
  );
}

export function minimizeOthers(tree: LayoutNode, terminalId: number): LayoutNode {
  const visible = visiblePaneIds(tree);
  if (visible.length === 1 && visible[0] === terminalId) return tree;
  return transformPanes(tree, (leaf) => ({
    ...leaf,
    minified: leaf.terminal_id !== terminalId,
  }));
}

export function isHidden(node: LayoutNode): boolean {
  if (node.type === "pane") return node.minified;
  return node.children.every(isHidden);
}

export function expandVisibleSizes(
  storedSizes: number[],
  visibleIndices: number[],
  visibleSizes: number[],
): number[] {
  const visibleTotal = visibleIndices.reduce(
    (sum, index) => sum + storedSizes[index],
    0,
  );
  const scale = visibleTotal > 0 ? visibleTotal : 1;
  const next = [...storedSizes];
  visibleIndices.forEach((childIndex, slot) => {
    next[childIndex] = visibleSizes[slot] * scale;
  });
  return next;
}

export function splitPane(
  tree: LayoutNode,
  targetTerminalId: number,
  dir: SplitDir,
  newTerminalId: number,
): LayoutNode {
  return transformPanes(tree, (leaf) => {
    if (leaf.terminal_id !== targetTerminalId) return leaf;
    const fresh: PaneNode = {
      type: "pane",
      terminal_id: newTerminalId,
      minified: false,
    };
    return { type: "split", dir, sizes: [0.5, 0.5], children: [leaf, fresh] };
  });
}

export function closePane(tree: LayoutNode, terminalId: number): LayoutNode | null {
  return prunePane(tree, terminalId);
}

export function resizeSplit(
  tree: LayoutNode,
  path: number[],
  sizes: number[],
): LayoutNode {
  if (tree.type !== "split") return tree;
  if (path.length === 0) return { ...tree, sizes };
  const [head, ...rest] = path;
  return {
    ...tree,
    children: tree.children.map((child, index) =>
      index === head ? resizeSplit(child, rest, sizes) : child,
    ),
  };
}

function transformPanes(
  node: LayoutNode,
  fn: (leaf: PaneNode) => LayoutNode,
): LayoutNode {
  if (node.type === "pane") return fn(node);
  return { ...node, children: node.children.map((child) => transformPanes(child, fn)) };
}

function prunePane(node: LayoutNode, removeId: number): LayoutNode | null {
  if (node.type === "pane") {
    return node.terminal_id === removeId ? null : node;
  }
  const keptChildren: LayoutNode[] = [];
  const keptSizes: number[] = [];
  node.children.forEach((child, index) => {
    const pruned = prunePane(child, removeId);
    if (pruned !== null) {
      keptChildren.push(pruned);
      keptSizes.push(node.sizes[index]);
    }
  });
  if (keptChildren.length === 0) return null;
  if (keptChildren.length === 1) return keptChildren[0];
  const sizes =
    keptChildren.length === node.children.length ? node.sizes : renormalize(keptSizes);
  return { type: "split", dir: node.dir, sizes, children: keptChildren };
}

function renormalize(sizes: number[]): number[] {
  const total = sizes.reduce((sum, size) => sum + size, 0);
  if (total <= 0) return sizes.map(() => 1 / sizes.length);
  return sizes.map((size) => size / total);
}
