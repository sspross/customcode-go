import { describe, expect, it } from "vitest";
import type { ConfigDir, ConfigDirFile } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import {
  ancestorKeys,
  type ColumnRow,
  type ColumnView,
  columnRowKey,
  columnRows,
  columnView,
  filterColumnRows,
  initialColumnExpanded,
  treeKeyAction,
} from "@/workspace/config-dir-nav";
import type { ConfigSection } from "@/workspace/config-section";

const file = (
  path: string,
  section: ConfigSection = "shared",
  overrides: Partial<ConfigDirFile> = {},
): ConfigDirFile => configDirFile(path, { section, ...overrides });

const dir = (files: ConfigDirFile[], resolved?: ConfigDir["resolved"]): ConfigDir => ({
  files,
  resolved:
    resolved ??
    Object.fromEntries(
      (["claude", "pi"] as const).map((harness) => [
        harness,
        files
          .filter((f) => f.section === "shared" || f.section === harness)
          .map((f) => ({ path: f.path, section: f.section })),
      ]),
    ),
  machine_local: {
    filenames: [],
    root_filenames: [],
    filename_suffixes: [],
    directory_prefixes: [],
  },
  harness_targets: { claude: "~/.customcode/claude", pi: "~/.customcode/pi" },
});

const rowPaths = (rows: readonly ColumnRow[]): string[] =>
  rows.map((row) => row.node.path);

const allRows = (view: ColumnView): ColumnRow[] => {
  const keys = new Set<string>();
  const collect = () => columnRows(view, keys);
  let rows = collect();
  for (;;) {
    const closed = rows.find((row) => row.node.kind === "dir" && !row.expanded);
    if (closed == null) return rows;
    keys.add(closed.key);
    rows = collect();
  }
};

describe("columnRowKey", () => {
  it("keys the store columns by the file's own address", () => {
    expect(columnRowKey("shared", "claude", "CLAUDE.md")).toBe("shared:CLAUDE.md");
    expect(columnRowKey("harness", "claude", "CLAUDE.md")).toBe("claude:CLAUDE.md");
    expect(columnRowKey("harness", "pi", "AGENTS.md")).toBe("pi:AGENTS.md");
  });

  it("keys the result column by the column, not the picked Harness", () => {
    expect(columnRowKey("result", "claude", "CLAUDE.md")).toBe("result:CLAUDE.md");
    expect(columnRowKey("result", "pi", "CLAUDE.md")).toBe("result:CLAUDE.md");
  });
});

describe("columnView: the store columns", () => {
  const files = [
    file("CLAUDE.md", "shared"),
    file("CLAUDE.md", "claude"),
    file("AGENTS.md", "pi"),
  ];

  it("shows each column its own section's rows and nothing else", () => {
    const shared = allRows(columnView(dir(files), "shared", "claude"));
    const claude = allRows(columnView(dir(files), "harness", "claude"));
    const pi = allRows(columnView(dir(files), "harness", "pi"));
    expect(rowPaths(shared)).toEqual(["CLAUDE.md"]);
    expect(rowPaths(claude)).toEqual(["CLAUDE.md"]);
    expect(rowPaths(pi)).toEqual(["AGENTS.md"]);
  });

  it("colours every row by the column's own section", () => {
    const shared = allRows(columnView(dir(files), "shared", "claude"));
    const claude = allRows(columnView(dir(files), "harness", "claude"));
    expect(shared[0].origin).toBe("shared");
    expect(shared[0].entry).toEqual({ section: "shared", path: "CLAUDE.md" });
    expect(claude[0].origin).toBe("claude");
    expect(claude[0].entry).toEqual({ section: "claude", path: "CLAUDE.md" });
  });

  it("marks the harness rows that win over a shared path, a skill at its directory", () => {
    const store = dir([
      file("TEST.md", "shared"),
      file("TEST.md", "claude"),
      file("skills/tdd/SKILL.md", "shared"),
      file("skills/tdd/SKILL.md", "claude"),
      file("settings.json", "claude"),
    ]);
    const rows = allRows(columnView(store, "harness", "claude"));
    const byPath = new Map(rows.map((row) => [row.node.path, row]));
    expect(byPath.get("TEST.md")?.override).toBe(true);
    expect(byPath.get("skills/tdd")?.override).toBe(true);
    expect(byPath.get("skills/tdd/SKILL.md")?.override).toBe(false);
    expect(byPath.get("settings.json")?.override).toBe(false);
    const shared = allRows(columnView(store, "shared", "claude"));
    expect(shared.every((row) => !row.override)).toBe(true);
  });
});

describe("columnView: the result column", () => {
  const files = [
    file("TEST.md", "shared"),
    file("TEST.md", "claude"),
    file("CLAUDE.md", "shared"),
  ];

  it("shows exactly what the resolved listing serves, never the store's union", () => {
    const store = dir(files, {
      claude: [
        { path: "TEST.md", section: "claude" },
        { path: "CLAUDE.md", section: "shared" },
      ],
      pi: [
        { path: "TEST.md", section: "shared" },
        { path: "CLAUDE.md", section: "shared" },
      ],
    });
    const rows = allRows(columnView(store, "result", "claude"));
    expect(rowPaths(rows).sort()).toEqual(["CLAUDE.md", "TEST.md"]);
  });

  it("colours each row by the section the server resolved it from", () => {
    const store = dir(files, {
      claude: [
        { path: "TEST.md", section: "claude" },
        { path: "CLAUDE.md", section: "shared" },
      ],
      pi: [],
    });
    const rows = allRows(columnView(store, "result", "claude"));
    const byPath = new Map(rows.map((row) => [row.node.path, row]));
    expect(byPath.get("TEST.md")?.origin).toBe("claude");
    expect(byPath.get("CLAUDE.md")?.origin).toBe("shared");
  });

  it("opens a result row as the store row its bytes came from", () => {
    const store = dir(files, {
      claude: [{ path: "TEST.md", section: "claude" }],
      pi: [{ path: "TEST.md", section: "shared" }],
    });
    const claude = allRows(columnView(store, "result", "claude"));
    const pi = allRows(columnView(store, "result", "pi"));
    expect(claude[0].entry).toEqual({ section: "claude", path: "TEST.md" });
    expect(pi[0].entry).toEqual({ section: "shared", path: "TEST.md" });
  });

  it("keeps a directory shared-coloured while anything shared is beneath it", () => {
    const store = dir(
      [file("skills/tdd/SKILL.md", "claude"), file("skills/other/SKILL.md", "shared")],
      {
        claude: [
          { path: "skills/tdd/SKILL.md", section: "claude" },
          { path: "skills/other/SKILL.md", section: "shared" },
        ],
        pi: [],
      },
    );
    const rows = allRows(columnView(store, "result", "claude"));
    const byPath = new Map(rows.map((row) => [row.node.path, row]));
    expect(byPath.get("skills/tdd")?.origin).toBe("claude");
    expect(byPath.get("skills/other")?.origin).toBe("shared");
    expect(byPath.get("skills")?.origin).toBe("shared");
  });

  it("carries the store row's verdict onto the joined result row", () => {
    const store = dir(
      [
        file("skills/customcode-notebook/SKILL.md", "shared", {
          read_only: true,
          read_only_reason: "customcode's own code",
        }),
      ],
      {
        claude: [{ path: "skills/customcode-notebook/SKILL.md", section: "shared" }],
        pi: [],
      },
    );
    const rows = allRows(columnView(store, "result", "claude"));
    const skill = rows.find(
      (row) => row.node.path === "skills/customcode-notebook/SKILL.md",
    );
    expect(skill?.node.kind).toBe("file");
    expect(skill?.node.kind === "file" && skill.node.readOnly).toBe(true);
  });
});

describe("columnRows: expansion", () => {
  const view = columnView(
    dir([file("skills/tdd/SKILL.md"), file("skills/tdd/notes.md"), file("CLAUDE.md")]),
    "shared",
    "claude",
  );

  it("stops at a collapsed directory", () => {
    const rows = columnRows(
      view,
      new Set([columnRowKey("shared", "claude", "skills")]),
    );
    expect(rowPaths(rows)).toEqual(["skills", "skills/tdd", "CLAUDE.md"]);
  });

  it("follows an expanded directory with its children", () => {
    const rows = columnRows(
      view,
      new Set([
        columnRowKey("shared", "claude", "skills"),
        columnRowKey("shared", "claude", "skills/tdd"),
      ]),
    );
    expect(rowPaths(rows)).toEqual([
      "skills",
      "skills/tdd",
      "skills/tdd/notes.md",
      "skills/tdd/SKILL.md",
      "CLAUDE.md",
    ]);
    expect(rows.map((row) => row.depth)).toEqual([0, 1, 2, 2, 0]);
  });
});

describe("filterColumnRows", () => {
  const view = columnView(
    dir([
      file("skills/mp-tdd/SKILL.md"),
      file("skills/other/SKILL.md"),
      file("CLAUDE.md"),
    ]),
    "shared",
    "claude",
  );

  it("keeps matches under their ancestors, all expanded", () => {
    const rows = filterColumnRows(view, "tdd");
    expect(rowPaths(rows)).toEqual([
      "skills",
      "skills/mp-tdd",
      "skills/mp-tdd/SKILL.md",
    ]);
    expect(rows.every((row) => row.node.kind !== "dir" || row.expanded)).toBe(true);
  });

  it("matches the full path, case-insensitively", () => {
    expect(rowPaths(filterColumnRows(view, "claude"))).toEqual(["CLAUDE.md"]);
  });

  it("drops a directory with no matching descendant entirely", () => {
    expect(rowPaths(filterColumnRows(view, "nothing-here"))).toEqual([]);
  });
});

describe("initialColumnExpanded", () => {
  it("opens every plain directory and closes every skill directory", () => {
    const view = columnView(
      dir([file("skills/tdd/SKILL.md"), file("hooks/on-start.sh")]),
      "shared",
      "claude",
    );
    const expanded = initialColumnExpanded([view]);
    expect(expanded.has(columnRowKey("shared", "claude", "skills"))).toBe(true);
    expect(expanded.has(columnRowKey("shared", "claude", "hooks"))).toBe(true);
    expect(expanded.has(columnRowKey("shared", "claude", "skills/tdd"))).toBe(false);
  });

  it("keys each column's folds apart", () => {
    const store = dir([file("hooks/a.sh", "shared"), file("hooks/b.sh", "claude")]);
    const expanded = initialColumnExpanded([
      columnView(store, "shared", "claude"),
      columnView(store, "harness", "claude"),
      columnView(store, "result", "claude"),
    ]);
    expect(expanded.has("shared:hooks")).toBe(true);
    expect(expanded.has("claude:hooks")).toBe(true);
    expect(expanded.has("result:hooks")).toBe(true);
  });
});

describe("ancestorKeys", () => {
  it("names the folds on the way down to a file, outermost first", () => {
    expect(ancestorKeys("harness", "claude", "skills/tdd/SKILL.md")).toEqual([
      "claude:skills",
      "claude:skills/tdd",
    ]);
    expect(ancestorKeys("shared", "claude", "CLAUDE.md")).toEqual([]);
  });
});

describe("treeKeyAction", () => {
  const view = columnView(
    dir([file("skills/tdd/SKILL.md"), file("CLAUDE.md")]),
    "shared",
    "claude",
  );
  const closed = columnRows(view, new Set());
  const open = columnRows(
    view,
    new Set([
      columnRowKey("shared", "claude", "skills"),
      columnRowKey("shared", "claude", "skills/tdd"),
    ]),
  );

  it("steps with the arrows and stops at the ends", () => {
    expect(treeKeyAction("ArrowDown", closed, 0)).toEqual({ kind: "focus", index: 1 });
    expect(treeKeyAction("ArrowUp", closed, 0)).toBeNull();
    expect(treeKeyAction("ArrowDown", closed, closed.length - 1)).toBeNull();
  });

  it("opens a closed directory with → and closes an open one with ←", () => {
    expect(treeKeyAction("ArrowRight", closed, 0)).toEqual({
      kind: "expand",
      key: "shared:skills",
    });
    expect(treeKeyAction("ArrowLeft", open, 0)).toEqual({
      kind: "collapse",
      key: "shared:skills",
    });
  });

  it("walks → into an open directory and ← up to the parent", () => {
    expect(treeKeyAction("ArrowRight", open, 0)).toEqual({ kind: "focus", index: 1 });
    const fileIndex = open.findIndex((row) => row.node.path === "skills/tdd/SKILL.md");
    expect(treeKeyAction("ArrowLeft", open, fileIndex)).toEqual({
      kind: "focus",
      index: open.findIndex((row) => row.node.path === "skills/tdd"),
    });
  });

  it("activates with Enter and Space, and jumps with Home/End", () => {
    expect(treeKeyAction("Enter", closed, 1)).toEqual({ kind: "activate", index: 1 });
    expect(treeKeyAction(" ", closed, 0)).toEqual({ kind: "activate", index: 0 });
    expect(treeKeyAction("Home", closed, 1)).toEqual({ kind: "focus", index: 0 });
    expect(treeKeyAction("End", closed, 0)).toEqual({
      kind: "focus",
      index: closed.length - 1,
    });
  });

  it("claims nothing else, so typing reaches the filter", () => {
    expect(treeKeyAction("a", closed, 0)).toBeNull();
    expect(treeKeyAction("Escape", closed, 0)).toBeNull();
    expect(treeKeyAction("ArrowDown", [], 0)).toBeNull();
  });
});
