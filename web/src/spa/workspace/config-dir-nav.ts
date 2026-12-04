import type { ConfigDir, ConfigDirFile } from "@/api/types";
import {
  ancestorDirectories,
  isSkillDirectory,
  overrideMarkerPaths,
} from "@/workspace/config-dir-override";
import {
  type ConfigEntry,
  type ConfigSection,
  entryKey,
  type HarnessSection,
  SHARED_SECTION,
} from "@/workspace/config-section";
import {
  type ConfigNode,
  type ConfigRow,
  type ConfigTree,
  configTree,
} from "@/workspace/config-tree";

export type ColumnKind = "shared" | "harness" | "result";

export function columnRowKey(
  column: ColumnKind,
  harness: HarnessSection,
  path: string,
): string {
  if (column === "shared") return entryKey({ section: SHARED_SECTION, path });
  if (column === "harness") return entryKey({ section: harness, path });
  return `result:${path}`;
}

export interface ColumnView {
  column: ColumnKind;
  harness: HarnessSection;
  tree: ConfigTree;
  origins: ReadonlyMap<string, ConfigSection>;
  overridePaths: ReadonlySet<string>;
}

const NO_ORIGINS: ReadonlyMap<string, ConfigSection> = new Map();
const NO_MARKS: ReadonlySet<string> = new Set<string>();

export function columnView(
  configDir: ConfigDir,
  column: ColumnKind,
  harness: HarnessSection,
): ColumnView {
  if (column !== "result") {
    const section = column === "shared" ? SHARED_SECTION : harness;
    return {
      column,
      harness,
      tree: configTree(configDir.files.filter((file) => file.section === section)),
      origins: NO_ORIGINS,
      overridePaths:
        column === "harness" ? overrideMarkerPaths(configDir.files, harness) : NO_MARKS,
    };
  }

  const byKey = new Map<string, ConfigDirFile>(
    configDir.files.map((file) => [entryKey(file), file]),
  );
  const resolved = configDir.resolved[harness] ?? [];
  const files: ConfigDirFile[] = [];
  const origins = new Map<string, ConfigSection>();
  const dirHoldsShared = new Map<string, boolean>();
  for (const entry of resolved) {
    const stored = byKey.get(entryKey(entry)) ?? {
      path: entry.path,
      section: entry.section,
      size_bytes: 0,
      read_only: true,
      read_only_reason: null,
      deploy_owned: false,
      override: { kind: "none", unit: null, path: null, reason: null },
    };
    files.push(stored);
    origins.set(entry.path, entry.section);
    for (const directory of ancestorDirectories(entry.path)) {
      const holdsShared =
        (dirHoldsShared.get(directory) ?? false) || entry.section === SHARED_SECTION;
      dirHoldsShared.set(directory, holdsShared);
    }
  }
  for (const [directory, holdsShared] of dirHoldsShared) {
    origins.set(directory, holdsShared ? SHARED_SECTION : harness);
  }
  return {
    column,
    harness,
    tree: configTree(files),
    origins,
    overridePaths: NO_MARKS,
  };
}

export interface ColumnRow extends ConfigRow {
  column: ColumnKind;
  origin: ConfigSection;
  entry: ConfigEntry;
  key: string;
  fileKey: string;
  override: boolean;
}

function rowOrigin(view: ColumnView, path: string): ConfigSection {
  if (view.column === "harness") return view.harness;
  return view.origins.get(path) ?? SHARED_SECTION;
}

function makeRow(
  view: ColumnView,
  node: ConfigNode,
  depth: number,
  expanded: boolean,
): ColumnRow {
  const origin = rowOrigin(view, node.path);
  const entry: ConfigEntry = { section: origin, path: node.path };
  return {
    node,
    depth,
    expanded,
    column: view.column,
    origin,
    entry,
    key: columnRowKey(view.column, view.harness, node.path),
    fileKey: entryKey(entry),
    override: view.overridePaths.has(node.path),
  };
}

function walk(
  view: ColumnView,
  nodes: readonly ConfigNode[],
  expandedKeys: ReadonlySet<string>,
  depth: number,
  rows: ColumnRow[],
): void {
  for (const node of nodes) {
    const expanded =
      node.kind === "dir" &&
      expandedKeys.has(columnRowKey(view.column, view.harness, node.path));
    rows.push(makeRow(view, node, depth, expanded));
    if (expanded) walk(view, node.children, expandedKeys, depth + 1, rows);
  }
}

export function columnRows(
  view: ColumnView,
  expandedKeys: ReadonlySet<string>,
): ColumnRow[] {
  const rows: ColumnRow[] = [];
  walk(view, view.tree.children, expandedKeys, 0, rows);
  return rows;
}

function matching(
  view: ColumnView,
  nodes: readonly ConfigNode[],
  needle: string,
  depth: number,
  rows: ColumnRow[],
): boolean {
  let kept = false;
  for (const node of nodes) {
    if (node.kind === "file") {
      if (node.path.toLowerCase().includes(needle)) {
        rows.push(makeRow(view, node, depth, false));
        kept = true;
      }
      continue;
    }
    const index = rows.length;
    rows.push(makeRow(view, node, depth, true));
    if (matching(view, node.children, needle, depth + 1, rows)) kept = true;
    else rows.splice(index, 1);
  }
  return kept;
}

export function filterColumnRows(view: ColumnView, query: string): ColumnRow[] {
  const needle = query.trim().toLowerCase();
  const rows: ColumnRow[] = [];
  matching(view, view.tree.children, needle, 0, rows);
  return rows;
}

function openAll(
  view: ColumnView,
  nodes: readonly ConfigNode[],
  into: Set<string>,
): void {
  for (const node of nodes) {
    if (node.kind !== "dir" || isSkillDirectory(node.path)) continue;
    into.add(columnRowKey(view.column, view.harness, node.path));
    openAll(view, node.children, into);
  }
}

export function initialColumnExpanded(views: readonly ColumnView[]): Set<string> {
  const expanded = new Set<string>();
  for (const view of views) {
    openAll(view, view.tree.children, expanded);
  }
  return expanded;
}

export function ancestorKeys(
  column: ColumnKind,
  harness: HarnessSection,
  path: string,
): string[] {
  return ancestorDirectories(path).map((directory) =>
    columnRowKey(column, harness, directory),
  );
}

export type TreeAction =
  | { kind: "focus"; index: number }
  | { kind: "expand"; key: string }
  | { kind: "collapse"; key: string }
  | { kind: "activate"; index: number };

function parentIndex(rows: readonly ColumnRow[], index: number): number | null {
  const here = rows[index];
  for (let at = index - 1; at >= 0; at -= 1) {
    if (rows[at].depth < here.depth) return at;
  }
  return null;
}

export function treeKeyAction(
  key: string,
  rows: readonly ColumnRow[],
  index: number,
): TreeAction | null {
  if (rows.length === 0) return null;
  const at = Math.min(Math.max(index, 0), rows.length - 1);
  const here = rows[at];
  switch (key) {
    case "ArrowDown":
      return at + 1 < rows.length ? { kind: "focus", index: at + 1 } : null;
    case "ArrowUp":
      return at > 0 ? { kind: "focus", index: at - 1 } : null;
    case "Home":
      return at === 0 ? null : { kind: "focus", index: 0 };
    case "End":
      return at === rows.length - 1 ? null : { kind: "focus", index: rows.length - 1 };
    case "ArrowRight": {
      if (here.node.kind !== "dir") return null;
      if (!here.expanded) return { kind: "expand", key: here.key };
      return at + 1 < rows.length ? { kind: "focus", index: at + 1 } : null;
    }
    case "ArrowLeft": {
      if (here.node.kind === "dir" && here.expanded) {
        return { kind: "collapse", key: here.key };
      }
      const parent = parentIndex(rows, at);
      return parent == null ? null : { kind: "focus", index: parent };
    }
    case "Enter":
    case " ":
      return { kind: "activate", index: at };
    default:
      return null;
  }
}
