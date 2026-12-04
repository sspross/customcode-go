import { describe, expect, it } from "vitest";
import type { ConfigDirFile, SkillSource, SkillUpdateResult } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import {
  currentPicks,
  importedDirectories,
  relativeTime,
  removalFacts,
  removalSummary,
  shortSha,
  sourceFacts,
  sourceUrl,
  updateSummary,
} from "@/workspace/skill-sources";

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

function file(path: string, overrides: Partial<ConfigDirFile> = {}): ConfigDirFile {
  return configDirFile(path, { size_bytes: 10, ...overrides });
}

function result(overrides: Partial<SkillUpdateResult> = {}): SkillUpdateResult {
  return {
    files_added: 0,
    files_updated: 0,
    files_removed: 0,
    skills_added: [],
    skills_unticked: [],
    skills_removed: [],
    imported_sha: "9f1c2ab",
    rucksack: {
      config_dir: {
        files: [],
        resolved: {},
        machine_local: {
          filenames: [],
          root_filenames: [],
          filename_suffixes: [],
          directory_prefixes: [],
        },
        harness_targets: {},
      },
      env: [],
      skill_sources: [],
    },
    ...overrides,
  };
}

describe("importedDirectories", () => {
  it("collects every present pick's directory, across sources", () => {
    const sources = [
      source({
        skills: [
          { name: "tdd", directory: "skills/tdd", state: "present" },
          { name: "research", directory: "skills/research", state: "present" },
          { name: "grilling", directory: "skills/grilling", state: "missing" },
        ],
      }),
      source({
        id: 2,
        owner_repo: "mattpocock/skills",
        skills: [
          { name: "prototype", directory: "skills/prototype", state: "present" },
        ],
      }),
    ];

    expect(importedDirectories(sources)).toEqual(
      new Set(["skills/tdd", "skills/research", "skills/prototype"]),
    );
  });

  it("leaves out a pick with no files — there is no directory to mark", () => {
    expect(
      importedDirectories([
        source({
          skills: [{ name: "tdd", directory: "skills/tdd", state: "missing" }],
        }),
      ]),
    ).toEqual(new Set());
  });
});

describe("shortSha", () => {
  it("shows the seven characters a human compares", () => {
    expect(shortSha("9f1c2ab3456789deadbeef")).toBe("9f1c2ab");
    expect(shortSha("9f1c2")).toBe("9f1c2");
  });
});

describe("sourceUrl", () => {
  it("is the repo the owner/repo is short for", () => {
    expect(sourceUrl(source())).toBe("https://github.com/octo/skills");
  });
});

describe("relativeTime", () => {
  const now = new Date("2026-07-30T12:00:00Z");

  it("names the coarsest unit that still says something", () => {
    expect(relativeTime("2026-07-30T11:59:30Z", now)).toBe("just now");
    expect(relativeTime("2026-07-30T11:59:00Z", now)).toBe("1 minute ago");
    expect(relativeTime("2026-07-30T11:20:00Z", now)).toBe("40 minutes ago");
    expect(relativeTime("2026-07-30T09:00:00Z", now)).toBe("3 hours ago");
    expect(relativeTime("2026-07-24T12:00:00Z", now)).toBe("6 days ago");
    expect(relativeTime("2026-05-30T12:00:00Z", now)).toBe("2 months ago");
    expect(relativeTime("2024-07-30T12:00:00Z", now)).toBe("2 years ago");
  });

  it("reads a future instant as just now rather than negative staleness", () => {
    expect(relativeTime("2026-07-30T18:00:00Z", now)).toBe("just now");
  });

  it("is null for anything unparseable, so the field can be dropped", () => {
    expect(relativeTime("", now)).toBeNull();
    expect(relativeTime("whenever", now)).toBeNull();
  });
});

describe("sourceFacts", () => {
  const now = new Date("2026-08-02T00:00:00Z");

  it("states tracking, sha and import age in that order, and counts nothing", () => {
    const facts = sourceFacts(
      source({
        skills: [
          { name: "tdd", directory: "skills/tdd", state: "present" },
          { name: "research", directory: "skills/research", state: "present" },
        ],
      }),
      now,
    );

    expect(facts.fields.map((field) => field.text)).toEqual([
      "tracking HEAD",
      "9f1c2ab",
      "imported 3 days ago",
    ]);
  });

  it("carries the whole sha behind its seven characters", () => {
    const sha = sourceFacts(source(), now).fields.find(
      (field) => field.text === "9f1c2ab",
    );
    expect(sha?.title).toBe("9f1c2ab3456789");
  });

  it("drops a field the payload leaves empty rather than printing it hollow", () => {
    const facts = sourceFacts(
      source({ imported_sha: "", tracked_ref: "", imported_at: "" }),
      now,
    );
    expect(facts.fields).toEqual([]);
  });
});

describe("updateSummary", () => {
  it("reports the counts in the order updated, added, removed", () => {
    expect(
      updateSummary(result({ files_updated: 3, files_added: 1, files_removed: 1 })),
    ).toBe("3 updated, 1 added, 1 removed.");
  });

  it("says so when nothing moved", () => {
    expect(updateSummary(result())).toBe("Nothing to update.");
  });

  it("names the skills upstream dropped after the counts", () => {
    expect(updateSummary(result({ files_removed: 2, skills_removed: ["tdd"] }))).toBe(
      "2 removed. Upstream dropped tdd.",
    );
  });

  it("names what was added and what unticking removed, as separate clauses", () => {
    expect(
      updateSummary(
        result({
          files_added: 2,
          files_removed: 3,
          skills_added: ["grilling"],
          skills_unticked: ["tdd"],
          skills_removed: ["research"],
        }),
      ),
    ).toBe(
      "2 added, 3 removed. Added grilling. Removed tdd. Upstream dropped research.",
    );
  });
});

describe("currentPicks", () => {
  it("is every recorded pick, so the picker opens ticked as the source stands", () => {
    expect(
      currentPicks(
        source({
          skills: [
            { name: "tdd", directory: "skills/tdd", state: "present" },
            { name: "research", directory: "skills/research", state: "present" },
          ],
        }),
      ),
    ).toEqual(["tdd", "research"]);
  });

  it("keeps a pick whose files went missing ticked", () => {
    expect(
      currentPicks(
        source({
          skills: [{ name: "tdd", directory: "skills/tdd", state: "missing" }],
        }),
      ),
    ).toEqual(["tdd"]);
  });
});

describe("removalFacts", () => {
  const listing = [
    file("skills/tdd/SKILL.md"),
    file("skills/tdd/references/loop.md"),
    file("skills/research/SKILL.md"),
    file("skills/hand-written/SKILL.md"),
    file("CLAUDE.md"),
  ];

  it("names every present pick as going — a removal takes all of them", () => {
    const facts = removalFacts(
      source({
        skills: [
          { name: "research", directory: "skills/research", state: "present" },
          { name: "tdd", directory: "skills/tdd", state: "present" },
        ],
      }),
      listing,
    );

    expect(facts.going).toEqual(["research", "tdd"]);
  });

  it("leaves a pick with no files out — it is already gone", () => {
    const facts = removalFacts(
      source({
        skills: [
          { name: "tdd", directory: "skills/tdd", state: "present" },
          { name: "gone", directory: "skills/gone", state: "missing" },
        ],
      }),
      listing,
    );

    expect(facts.going).toEqual(["tdd"]);
  });

  it("counts every file under a going skill", () => {
    const facts = removalFacts(
      source({
        skills: [
          { name: "research", directory: "skills/research", state: "present" },
          { name: "tdd", directory: "skills/tdd", state: "present" },
        ],
      }),
      listing,
    );

    expect(facts.fileCount).toBe(3);
  });

  it("stops at the directory boundary — tdd never carries off tdd-course", () => {
    const facts = removalFacts(
      source({
        skills: [{ name: "tdd", directory: "skills/tdd", state: "present" }],
      }),
      [
        file("skills/tdd/SKILL.md"),
        file("skills/tdd-course/SKILL.md"),
        file("skills/tdd-course/references/one.md"),
      ],
    );

    expect(facts.fileCount).toBe(1);
  });

  it("counts only the skills in the bag: a pick whose files went is not one", () => {
    const listed = source({
      skills: [
        { name: "research", directory: "skills/research", state: "present" },
        { name: "tdd", directory: "skills/tdd", state: "present" },
        { name: "gone", directory: "skills/gone", state: "missing" },
      ],
    });

    expect(removalFacts(listed, listing).skillCount).toBe(2);
  });

  it("is an empty blast radius for a source that owns nothing", () => {
    const facts = removalFacts(
      source({
        skills: [{ name: "gone", directory: "skills/gone", state: "missing" }],
      }),
      [file("CLAUDE.md")],
    );

    expect(facts).toEqual({
      going: [],
      goingDirectories: [],
      fileCount: 0,
      skillCount: 0,
    });
  });

  it("hands back the going skills' directories, for the view to close over", () => {
    const facts = removalFacts(
      source({
        skills: [
          { name: "research", directory: "skills/research", state: "present" },
          { name: "tdd", directory: "skills/tdd", state: "missing" },
        ],
      }),
      listing,
    );

    expect(facts.goingDirectories).toEqual(["skills/research"]);
  });
});

describe("removalSummary", () => {
  const listing = [file("skills/tdd/SKILL.md"), file("skills/research/SKILL.md")];

  it("reports what went, in skills and files", () => {
    const removed = source({
      skills: [
        { name: "research", directory: "skills/research", state: "present" },
        { name: "tdd", directory: "skills/tdd", state: "present" },
      ],
    });

    expect(removalSummary(removed, removalFacts(removed, listing))).toBe(
      "Removed octo/skills — 2 skills, 2 files.",
    );
  });

  it("counts one skill and one file in the singular", () => {
    const removed = source({
      skills: [
        { name: "research", directory: "skills/research", state: "present" },
        { name: "tdd", directory: "skills/tdd", state: "missing" },
      ],
    });

    expect(removalSummary(removed, removalFacts(removed, listing))).toBe(
      "Removed octo/skills — 1 skill, 1 file.",
    );
  });

  it("says plainly when a source owned nothing", () => {
    const removed = source({ skills: [] });

    expect(removalSummary(removed, removalFacts(removed, [file("CLAUDE.md")]))).toBe(
      "Removed octo/skills — it owned nothing, so nothing the Machines carry changed.",
    );
  });
});
