import { describe, expect, it } from "vitest";
import type { ConfigDirFile } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import {
  type ConfigDirNode,
  type ConfigNode,
  configTree,
  fileName,
  formatSize,
  toggleExpanded,
} from "@/workspace/config-tree";

const file = (
  path: string,
  size_bytes: number,
  read_only = false,
  deploy_owned = false,
): ConfigDirFile =>
  configDirFile(path, {
    size_bytes,
    read_only,
    read_only_reason: read_only ? "customcode's own code." : null,
    deploy_owned,
  });

const shape = (nodes: readonly ConfigNode[], depth = 0): string[] =>
  nodes.flatMap((node) => [
    `${"  ".repeat(depth)}${node.name}${node.kind === "dir" ? "/" : ""}`,
    ...(node.kind === "dir" ? shape(node.children, depth + 1) : []),
  ]);

describe("configTree", () => {
  it("keeps root files as their own entries, sized", () => {
    const tree = configTree([file("settings.json", 512), file("CLAUDE.md", 4200)]);
    expect(tree.children).toEqual([
      {
        kind: "file",
        name: "CLAUDE.md",
        path: "CLAUDE.md",
        sizeBytes: 4200,
        readOnly: false,
        readOnlyReason: null,
        deployOwned: false,
        override: {
          kind: "available",
          unit: "file",
          path: "CLAUDE.md",
          reason: null,
        },
      },
      {
        kind: "file",
        name: "settings.json",
        path: "settings.json",
        sizeBytes: 512,
        readOnly: false,
        readOnlyReason: null,
        deployOwned: false,
        override: {
          kind: "available",
          unit: "file",
          path: "settings.json",
          reason: null,
        },
      },
    ]);
  });

  it("nests a directory's files under it, at every level", () => {
    const tree = configTree([
      file("skills/mp-tdd/SKILL.md", 1000),
      file("skills/mp-tdd/reference.md", 500),
      file("skills/mp-triage/SKILL.md", 250),
    ]);
    expect(shape(tree.children)).toEqual([
      "skills/",
      "  mp-tdd/",
      "    reference.md",
      "    SKILL.md",
      "  mp-triage/",
      "    SKILL.md",
    ]);
  });

  it("rolls a directory's count and size up from everything beneath it", () => {
    const tree = configTree([
      file("skills/mp-tdd/SKILL.md", 1000),
      file("skills/mp-tdd/deep/note.md", 500),
      file("skills/top.md", 250),
    ]);
    const skills = tree.children[0] as ConfigDirNode;
    expect(skills.fileCount).toBe(3);
    expect(skills.sizeBytes).toBe(1750);
    const mpTdd = skills.children[0] as ConfigDirNode;
    expect(mpTdd.name).toBe("mp-tdd");
    expect(mpTdd.fileCount).toBe(2);
    expect(mpTdd.sizeBytes).toBe(1500);
  });

  it("gives every node the path the API would be queried with", () => {
    const tree = configTree([file("skills/mp-tdd/SKILL.md", 10)]);
    const skills = tree.children[0] as ConfigDirNode;
    const mpTdd = skills.children[0] as ConfigDirNode;
    expect(skills.path).toBe("skills");
    expect(mpTdd.path).toBe("skills/mp-tdd");
    expect(mpTdd.children[0].path).toBe("skills/mp-tdd/SKILL.md");
  });

  it("sorts directories before files, each by name case-insensitively", () => {
    const tree = configTree([
      file("statusline.py", 1),
      file("CLAUDE.md", 1),
      file("hooks.json", 1),
      file("skills/a/SKILL.md", 1),
      file("agents/x.md", 1),
    ]);
    expect(tree.children.map((node) => node.name)).toEqual([
      "agents",
      "skills",
      "CLAUDE.md",
      "hooks.json",
      "statusline.py",
    ]);
  });

  it("totals every file the payload ships, however deep", () => {
    const tree = configTree([
      file("settings.json", 512),
      file("skills/a/SKILL.md", 1000),
      file("skills/b/c/SKILL.md", 488),
    ]);
    expect(tree.fileCount).toBe(3);
    expect(tree.sizeBytes).toBe(2000);
  });

  it("is empty for an empty payload rather than inventing a root", () => {
    expect(configTree([])).toEqual({
      children: [],
      fileCount: 0,
      sizeBytes: 0,
    });
  });

  it("marks customcode's own code read-only, straight off the listing", () => {
    const tree = configTree([file("statusline.py", 8500, true), file("CLAUDE.md", 40)]);
    const byName = Object.fromEntries(tree.children.map((n) => [n.name, n.readOnly]));
    expect(byName).toEqual({ "statusline.py": true, "CLAUDE.md": false });
  });

  it("makes a directory read-only when anything beneath it is", () => {
    const tree = configTree([
      file("skills/customcode-notebook/SKILL.md", 100, true),
      file("skills/mine/SKILL.md", 100),
    ]);
    const skills = tree.children[0] as ConfigDirNode;
    expect(skills.readOnly).toBe(true);
    const byName = Object.fromEntries(
      skills.children.map((node) => [node.name, node.readOnly]),
    );
    expect(byName).toEqual({ "customcode-notebook": true, mine: false });
  });

  it("marks a directory deploy-owned only when everything beneath it is", () => {
    const tree = configTree([
      file("skills/customcode-notebook/SKILL.md", 100, true, true),
      file("skills/mine/SKILL.md", 100),
    ]);
    const skills = tree.children[0] as ConfigDirNode;
    expect(skills.deployOwned).toBe(false);
    const byName = Object.fromEntries(
      skills.children.map((node) => [node.name, node.deployOwned]),
    );
    expect(byName).toEqual({ "customcode-notebook": true, mine: false });
  });

  it("leaves a directory of the user's own content deletable", () => {
    const tree = configTree([
      file("skills/mine/SKILL.md", 100),
      file("skills/mine/reference/deep.md", 50),
    ]);
    expect((tree.children[0] as ConfigDirNode).readOnly).toBe(false);
  });

  it("skips a blank path instead of naming an entry after nothing", () => {
    const tree = configTree([file("   ", 10), file("settings.json", 5)]);
    expect(tree.children.map((node) => node.name)).toEqual(["settings.json"]);
    expect(tree.fileCount).toBe(1);
    expect(tree.sizeBytes).toBe(5);
  });
});

describe("toggleExpanded", () => {
  it("opens a closed path and closes an open one", () => {
    const opened = toggleExpanded(new Set<string>(), "skills");
    expect([...opened]).toEqual(["skills"]);
    expect([...toggleExpanded(opened, "skills")]).toEqual([]);
  });

  it("leaves every other path alone, and never mutates the set it was given", () => {
    const before = new Set(["skills", "agents"]);
    const after = toggleExpanded(before, "skills");
    expect([...before]).toEqual(["skills", "agents"]);
    expect([...after]).toEqual(["agents"]);
  });
});

describe("formatSize", () => {
  it("prints whole bytes below a kilobyte", () => {
    expect(formatSize(0)).toBe("0 B");
    expect(formatSize(860)).toBe("860 B");
    expect(formatSize(999)).toBe("999 B");
  });

  it("keeps one decimal while a value is small enough for it to mean something", () => {
    expect(formatSize(1000)).toBe("1 kB");
    expect(formatSize(1500)).toBe("1.5 kB");
    expect(formatSize(9800)).toBe("9.8 kB");
  });

  it("drops the decimal once it is noise", () => {
    expect(formatSize(12345)).toBe("12 kB");
    expect(formatSize(750000)).toBe("750 kB");
  });

  it("promotes a value that rounds up to a full thousand", () => {
    expect(formatSize(999990)).toBe("1 MB");
  });

  it("carries on into megabytes", () => {
    expect(formatSize(1250000)).toBe("1.3 MB");
    expect(formatSize(45000000)).toBe("45 MB");
  });

  it("reads a negative or non-finite size as nothing, never as NaN", () => {
    expect(formatSize(-1)).toBe("0 B");
    expect(formatSize(Number.NaN)).toBe("0 B");
  });
});

describe("fileName", () => {
  it("names a file by its last segment", () => {
    expect(fileName("skills/mp-tdd/SKILL.md")).toBe("SKILL.md");
  });

  it("leaves a root file alone", () => {
    expect(fileName("CLAUDE.md")).toBe("CLAUDE.md");
  });

  it("names a directory written with a trailing slash", () => {
    expect(fileName("skills/mp-tdd/")).toBe("mp-tdd");
  });
});
