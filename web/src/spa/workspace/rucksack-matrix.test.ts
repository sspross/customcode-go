import { describe, expect, it } from "vitest";
import {
  cellChecked,
  columnLabels,
  type EnvReach,
  envCellKey,
  filterVariables,
  nextProjectIds,
} from "@/workspace/rucksack-matrix";

describe("nextProjectIds", () => {
  const reach: EnvReach = { project_ids: [1, 2] };

  it("ticks a Project in, leaving the others untouched", () => {
    expect(nextProjectIds({ project_ids: [1] }, 2, true)).toEqual({
      project_ids: [1, 2],
    });
  });

  it("unticks one Project, leaving the others untouched", () => {
    expect(nextProjectIds(reach, 1, false)).toEqual({ project_ids: [2] });
  });

  it("de-duplicates when ticking a Project already reached (idempotent)", () => {
    expect(nextProjectIds(reach, 2, true)).toEqual({ project_ids: [1, 2] });
  });

  it("unticking a Project it never reached is a no-op on the set", () => {
    expect(nextProjectIds(reach, 9, false)).toEqual({ project_ids: [1, 2] });
  });

  it("sends the whole set, so taking a variable out of every Project is expressible", () => {
    expect(nextProjectIds({ project_ids: [3] }, 3, false)).toEqual({
      project_ids: [],
    });
  });
});

describe("cellChecked", () => {
  it("reads whether the variable reaches that Project", () => {
    const reach: EnvReach = { project_ids: [1, 2] };
    expect(cellChecked(reach, 1)).toBe(true);
    expect(cellChecked(reach, 9)).toBe(false);
  });
});

describe("filterVariables", () => {
  const variables = [
    { name: "ANTHROPIC_API_KEY", value: "" },
    { name: "DEPLOY_HOST", value: "vm.example.com" },
    { name: "TZ", value: "Europe/Zurich" },
  ];

  it("keeps every row for an empty query", () => {
    expect(filterVariables(variables, "").map((v) => v.name)).toEqual([
      "ANTHROPIC_API_KEY",
      "DEPLOY_HOST",
      "TZ",
    ]);
    expect(filterVariables(variables, "   ")).toHaveLength(3);
  });

  it("matches a name, case-insensitively", () => {
    expect(filterVariables(variables, "anthropic").map((v) => v.name)).toEqual([
      "ANTHROPIC_API_KEY",
    ]);
  });

  it("matches a value, so a host is findable without its name", () => {
    expect(filterVariables(variables, "example.com").map((v) => v.name)).toEqual([
      "DEPLOY_HOST",
    ]);
  });

  it("leaves nothing when nothing matches", () => {
    expect(filterVariables(variables, "nope")).toEqual([]);
  });
});

describe("envCellKey", () => {
  it("is unique per variable × Project", () => {
    const keys = [
      envCellKey(1, 1),
      envCellKey(1, 2),
      envCellKey(2, 1),
      envCellKey(2, 2),
    ];
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("is stable for the same cell", () => {
    expect(envCellKey(3, 7)).toBe(envCellKey(3, 7));
  });
});

describe("columnLabels", () => {
  it("writes a name of seven characters or fewer out whole", () => {
    expect(columnLabels(["outpost", "web", "pi"])).toEqual(["outpost", "web", "pi"]);
  });

  it("cuts a longer name at six characters when that is already distinct", () => {
    expect(columnLabels(["customcode", "deployment"])).toEqual(["custom…", "deploy…"]);
  });

  it("raises the cut until a set sharing a prefix is distinct", () => {
    expect(columnLabels(["customcode-web", "customcode-api"])).toEqual([
      "customcode-w…",
      "customcode-a…",
    ]);
  });

  it("behaves for a set of one", () => {
    expect(columnLabels(["a-very-long-name"])).toEqual(["a-very…"]);
    expect(columnLabels(["web"])).toEqual(["web"]);
    expect(columnLabels([])).toEqual([]);
  });

  it("drops the ellipsis once the cut reaches the whole name", () => {
    expect(columnLabels(["customcode", "customcodX"])).toEqual([
      "customcode",
      "customcodX",
    ]);
  });

  it("leaves two Projects of the same name colliding rather than dressing it up", () => {
    expect(columnLabels(["duplicate", "duplicate"])).toEqual([
      "duplicate",
      "duplicate",
    ]);
  });

  it("keeps a short whole name apart from a cut one that starts with it", () => {
    expect(columnLabels(["custom", "customcode-web"])).toEqual(["custom", "custom…"]);
  });
});
