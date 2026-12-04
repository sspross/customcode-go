import type { ConfigDirFile, ConfigDirOverride } from "@/api/types";

export interface ConfigFileNode {
  kind: "file";
  name: string;
  path: string;
  sizeBytes: number;
  readOnly: boolean;
  readOnlyReason: string | null;
  deployOwned: boolean;
  override: ConfigDirOverride;
}

export interface ConfigDirNode {
  kind: "dir";
  name: string;
  path: string;
  children: ConfigNode[];
  fileCount: number;
  sizeBytes: number;
  readOnly: boolean;
  deployOwned: boolean;
}

export type ConfigNode = ConfigFileNode | ConfigDirNode;

export interface ConfigTree {
  children: ConfigNode[];
  fileCount: number;
  sizeBytes: number;
}

export function compareNodes(a: ConfigNode, b: ConfigNode): number {
  if (a.kind !== b.kind) return a.kind === "dir" ? -1 : 1;
  const left = a.name.toLowerCase();
  const right = b.name.toLowerCase();
  if (left !== right) return left < right ? -1 : 1;
  if (a.name === b.name) return 0;
  return a.name < b.name ? -1 : 1;
}

interface DirBuild {
  node: ConfigDirNode;
  dirs: Map<string, DirBuild>;
}

function newDir(name: string, path: string): DirBuild {
  return {
    node: {
      kind: "dir",
      name,
      path,
      children: [],
      fileCount: 0,
      sizeBytes: 0,
      readOnly: false,
      deployOwned: false,
    },
    dirs: new Map(),
  };
}

function settle(node: ConfigDirNode): void {
  node.children.sort(compareNodes);
  let fileCount = 0;
  let sizeBytes = 0;
  let readOnly = false;
  let deployOwned = node.children.length > 0;
  for (const child of node.children) {
    if (child.kind === "dir") {
      settle(child);
      fileCount += child.fileCount;
      sizeBytes += child.sizeBytes;
    } else {
      fileCount += 1;
      sizeBytes += child.sizeBytes;
    }
    readOnly = readOnly || child.readOnly;
    deployOwned = deployOwned && child.deployOwned;
  }
  node.fileCount = fileCount;
  node.sizeBytes = sizeBytes;
  node.readOnly = readOnly;
  node.deployOwned = deployOwned;
}

export function configTree(files: readonly ConfigDirFile[]): ConfigTree {
  const root = newDir("", "");

  for (const file of files) {
    const segments = file.path.split("/").filter((segment) => segment !== "");
    if (segments.length === 0 || file.path.trim() === "") continue;

    let dir = root;
    for (const segment of segments.slice(0, -1)) {
      let child = dir.dirs.get(segment);
      if (!child) {
        child = newDir(
          segment,
          dir.node.path === "" ? segment : `${dir.node.path}/${segment}`,
        );
        dir.dirs.set(segment, child);
        dir.node.children.push(child.node);
      }
      dir = child;
    }
    dir.node.children.push({
      kind: "file",
      name: segments[segments.length - 1],
      path: file.path,
      sizeBytes: file.size_bytes,
      readOnly: file.read_only,
      readOnlyReason: file.read_only_reason,
      deployOwned: file.deploy_owned,
      override: file.override,
    });
  }

  settle(root.node);
  return {
    children: root.node.children,
    fileCount: root.node.fileCount,
    sizeBytes: root.node.sizeBytes,
  };
}

export interface ConfigRow {
  node: ConfigNode;
  depth: number;
  expanded: boolean;
}

export function toggleExpanded(
  expandedKeys: ReadonlySet<string>,
  key: string,
): Set<string> {
  const next = new Set(expandedKeys);
  if (!next.delete(key)) next.add(key);
  return next;
}

export function fileName(path: string): string {
  const trimmed = path.endsWith("/") ? path.slice(0, -1) : path;
  return trimmed.slice(trimmed.lastIndexOf("/") + 1);
}

const SIZE_UNITS = ["B", "kB", "MB", "GB"] as const;

export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < SIZE_UNITS.length - 1) {
    value /= 1000;
    unit += 1;
  }
  const rounded =
    unit === 0 || value >= 10 ? Math.round(value) : Math.round(value * 10) / 10;
  if (rounded >= 1000 && unit < SIZE_UNITS.length - 1) {
    return `${Math.round(rounded / 100) / 10} ${SIZE_UNITS[unit + 1]}`;
  }
  return `${rounded} ${SIZE_UNITS[unit]}`;
}
