import { describe, expect, it } from "vitest";
import type { ConfigDirFile, ConfigDirOverride } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import {
  overrideFileCount,
  overrideMarkerPaths,
  overrideOffersByRow,
  skillDirectoryOf,
} from "@/workspace/config-dir-override";
import type { ConfigSection } from "@/workspace/config-section";

const file = (
  path: string,
  section: ConfigSection,
  overrides: Partial<ConfigDirFile> = {},
): ConfigDirFile => configDirFile(path, { section, ...overrides });

describe("skillDirectoryOf", () => {
  it("names the skill a file sits in", () => {
    expect(skillDirectoryOf("skills/tdd/SKILL.md")).toBe("skills/tdd");
    expect(skillDirectoryOf("skills/tdd/references/loop.md")).toBe("skills/tdd");
  });

  it("is nothing for a file loose in skills/, which is no skill at all", () => {
    expect(skillDirectoryOf("skills/README.md")).toBeNull();
  });

  it("is nothing outside the skills tree, or for the tree itself", () => {
    expect(skillDirectoryOf("skills")).toBeNull();
    expect(skillDirectoryOf("agents/reviewer.md")).toBeNull();
    expect(skillDirectoryOf("Skills/tdd/SKILL.md")).toBeNull();
  });
});

describe("overrideMarkerPaths", () => {
  it("marks the harness row that shadows a shared path", () => {
    const marks = overrideMarkerPaths(
      [file("TEST.md", "shared"), file("TEST.md", "claude")],
      "claude",
    );
    expect([...marks]).toEqual(["TEST.md"]);
  });

  it("marks nothing on a harness row no shared row answers", () => {
    expect([
      ...overrideMarkerPaths([file("settings.json", "claude")], "claude"),
    ]).toEqual([]);
  });

  it("marks a skill at its directory row, not its files", () => {
    const marks = overrideMarkerPaths(
      [
        file("skills/tdd/SKILL.md", "shared"),
        file("skills/tdd/references/loop.md", "shared"),
        file("skills/tdd/SKILL.md", "claude"),
      ],
      "claude",
    );
    expect(marks.has("skills/tdd")).toBe(true);
    expect(marks.has("skills/tdd/SKILL.md")).toBe(false);
  });

  it("marks the skill from any file under it, not only its SKILL.md", () => {
    const marks = overrideMarkerPaths(
      [
        file("skills/tdd/SKILL.md", "shared"),
        file("skills/tdd/references/loop.md", "claude"),
      ],
      "claude",
    );
    expect(marks.has("skills/tdd")).toBe(true);
  });

  it("leaves a harness skill of a name SHARED does not hold unmarked", () => {
    const marks = overrideMarkerPaths(
      [file("skills/other/SKILL.md", "shared"), file("skills/mine/SKILL.md", "claude")],
      "claude",
    );
    expect(marks.has("skills/mine")).toBe(false);
  });

  it("resolves a file loose in skills/ by path, since it is no skill", () => {
    const marks = overrideMarkerPaths(
      [file("skills/README.md", "shared"), file("skills/README.md", "claude")],
      "claude",
    );
    expect(marks.has("skills/README.md")).toBe(true);
  });

  it("answers per Harness, so Pi's marks are Pi's alone", () => {
    const files = [
      file("TEST.md", "shared"),
      file("TEST.md", "pi"),
      file("skills/tdd/SKILL.md", "shared"),
      file("skills/tdd/SKILL.md", "pi"),
    ];
    expect([...overrideMarkerPaths(files, "pi")].sort()).toEqual([
      "TEST.md",
      "skills/tdd",
    ]);
    expect([...overrideMarkerPaths(files, "claude")]).toEqual([]);
  });
});

describe("overrideFileCount", () => {
  const FILES = [
    file("TEST.md", "shared"),
    file("skills/tdd/SKILL.md", "shared"),
    file("skills/tdd/references/loop.md", "shared"),
    file("skills/tdd/notes.md", "claude"),
    file("skills/tdd-course/SKILL.md", "shared"),
  ];

  it("is one for a file", () => {
    expect(overrideFileCount(FILES, "TEST.md", "file")).toBe(1);
  });

  it("is every shared file under a skill, and only shared ones", () => {
    expect(overrideFileCount(FILES, "skills/tdd", "skill")).toBe(2);
  });

  it("stops at the separator, so a longer name is never counted in", () => {
    expect(overrideFileCount(FILES, "skills/tdd", "skill")).toBe(2);
    expect(overrideFileCount(FILES, "skills/tdd-course", "skill")).toBe(1);
  });
});

describe("overrideOffersByRow", () => {
  const offer = (
    kind: ConfigDirOverride["kind"],
    unit: ConfigDirOverride["unit"],
    path: string | null,
    reason: string | null = null,
  ): ConfigDirOverride => ({ kind, unit, path, reason });

  it("indexes an offer under the row the server addressed it to", () => {
    const files = [
      file("TEST.md", "shared"),
      file("skills/tdd/SKILL.md", "shared", {
        override: offer("elsewhere", "skill", "skills/tdd", "overridden whole"),
      }),
    ];

    const offers = overrideOffersByRow(files);

    expect(offers.get("TEST.md")?.unit).toBe("file");
    expect(offers.get("skills/tdd")?.unit).toBe("skill");
    expect(offers.has("skills/tdd/SKILL.md")).toBe(false);
  });

  it("indexes a refusal too, with no unit, so the row can say why", () => {
    const files = [
      file("skills/customcode-notebook/SKILL.md", "shared", {
        read_only: true,
        read_only_reason: "customcode's own code",
        override: offer(
          "refused",
          null,
          "skills/customcode-notebook",
          "no section may hold a copy",
        ),
      }),
      file("CLAUDE.md", "claude", { override: offer("none", null, null) }),
    ];

    const offers = overrideOffersByRow(files);

    expect([...offers.keys()]).toEqual(["skills/customcode-notebook"]);
    expect(offers.get("skills/customcode-notebook")?.unit).toBeNull();
  });

  it("keys a whole skill once, however many of its files point at it", () => {
    const wholeSkill = offer("elsewhere", "skill", "skills/tdd", "overridden whole");
    const files = [
      file("skills/tdd/SKILL.md", "shared", { override: wholeSkill }),
      file("skills/tdd/references/loop.md", "shared", { override: wholeSkill }),
    ];

    expect([...overrideOffersByRow(files).keys()]).toEqual(["skills/tdd"]);
  });
});
