import { describe, expect, it } from "vitest";
import type { SkillSource } from "@/api/types";
import {
  canImport,
  goneUpstream,
  isPickable,
  ownerRepoError,
  pickableNames,
  sourceForRepo,
  togglePicked,
} from "@/workspace/skill-import";

function source(overrides: Partial<SkillSource> = {}): SkillSource {
  return {
    id: 1,
    owner_repo: "octo/skills",
    tracked_ref: "HEAD",
    imported_sha: "9f1c2ab3456789",
    imported_at: "2026-07-30T00:00:00Z",
    skills: [],
    ...overrides,
  };
}

const row = (name: string, unavailable_reason: string | null = null) => ({
  name,
  unavailable_reason,
});

describe("ownerRepoError", () => {
  it("accepts a plain owner/repo", () => {
    expect(ownerRepoError("mattpocock/skills")).toBeNull();
    expect(ownerRepoError("  Octo-Cat/my_skills.v2  ")).toBeNull();
  });

  it("names the URL mistake specifically — it is the one people paste", () => {
    expect(ownerRepoError("https://github.com/mattpocock/skills")).toBe(
      "Give owner/repo, not a URL.",
    );
    expect(ownerRepoError("git@github.com:octo/skills")).toBe(
      "Give owner/repo, not a URL.",
    );
  });

  it("rejects anything that is not two real name segments", () => {
    for (const bad of [
      "",
      "   ",
      "octo",
      "octo/",
      "/skills",
      "octo//skills",
      "octo/skills/extra",
      "../../etc/passwd",
      "octo/../etc",
      ".hidden/skills",
      "octo/.hidden",
      "octo skills",
    ]) {
      expect(ownerRepoError(bad), bad).not.toBeNull();
    }
  });
});

describe("togglePicked", () => {
  it("ticks and unticks without reordering the list", () => {
    expect(togglePicked([], "tdd")).toEqual(["tdd"]);
    expect(togglePicked(["tdd", "research"], "grilling")).toEqual([
      "tdd",
      "research",
      "grilling",
    ]);
    expect(togglePicked(["tdd", "research"], "tdd")).toEqual(["research"]);
  });
});

describe("isPickable", () => {
  it("reads the server's verdict rather than forming one", () => {
    expect(isPickable(row("tdd"))).toBe(true);
    expect(isPickable(row("Data_Science", "that is no /command"))).toBe(false);
    expect(isPickable(row("tdd", "skills/tdd is already a skill you wrote"))).toBe(
      false,
    );
  });
});

describe("pickableNames", () => {
  it("keeps only the rows nothing stands in the way of", () => {
    const skills = [
      row("tdd"),
      row("Data_Science", "that is no /command"),
      row("research"),
      row("grilling", "already taken"),
    ];
    expect(pickableNames(skills)).toEqual(["tdd", "research"]);
  });
});

describe("canImport", () => {
  const skills = [row("tdd"), row("Data_Science", "that is no /command")];

  it("needs a valid repo and at least one pick", () => {
    expect(canImport("octo/skills", ["tdd"], skills)).toBe(true);
    expect(canImport("octo/skills", [], skills)).toBe(false);
    expect(canImport("not a repo", ["tdd"], skills)).toBe(false);
  });

  it("refuses a pick the server flagged, however it got ticked", () => {
    expect(canImport("octo/skills", ["Data_Science"], skills)).toBe(false);
    expect(canImport("octo/skills", ["tdd", "Data_Science"], skills)).toBe(false);
  });

  it("refuses a pick the listing does not offer at all", () => {
    expect(canImport("octo/skills", ["ghost"], skills)).toBe(false);
  });
});

describe("goneUpstream", () => {
  it("names the picks the listing no longer offers, flagged rows included as offered", () => {
    const skills = [row("tdd"), row("grilling", "already taken")];
    expect(goneUpstream(["tdd", "grilling", "ghost"], skills)).toEqual(["ghost"]);
  });
});

describe("sourceForRepo", () => {
  const sources = [
    source({ id: 1, owner_repo: "octo/skills" }),
    source({ id: 2, owner_repo: "mattpocock/skills" }),
  ];

  it("finds the source already holding the typed repository", () => {
    expect(sourceForRepo(sources, "mattpocock/skills")?.id).toBe(2);
  });

  it("trims the typed text, exactly as the server does before matching", () => {
    expect(sourceForRepo(sources, "  octo/skills  ")?.id).toBe(1);
  });

  it("is null when nothing holds it, so the flow stays an import", () => {
    expect(sourceForRepo(sources, "octo/other")).toBeNull();
    expect(sourceForRepo([], "octo/skills")).toBeNull();
  });

  it("is null for an empty field — nothing has been asked for yet", () => {
    expect(sourceForRepo(sources, "")).toBeNull();
    expect(sourceForRepo(sources, "   ")).toBeNull();
  });

  it("matches case-sensitively, because the server's key does", () => {
    expect(sourceForRepo(sources, "Octo/Skills")).toBeNull();
  });
});
