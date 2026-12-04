import { describe, expect, it } from "vitest";
import {
  CONFIG_SECTIONS,
  entryKey,
  HARNESS_SECTIONS,
  isHarnessSection,
  isUnderKey,
  SECTION_LABEL,
  SECTION_TITLE,
} from "@/workspace/config-section";

describe("the sections themselves", () => {
  it("is SHARED first, then one per Harness, in the server's own order", () => {
    expect(CONFIG_SECTIONS).toEqual([
      "shared",
      "claude",
      "pi",
      "opencode",
      "codex",
      "antigravity",
    ]);
    expect(CONFIG_SECTIONS.map((section) => SECTION_LABEL[section])).toEqual([
      "shared",
      "claude only",
      "pi only",
      "opencode only",
      "codex only",
      "antigravity only",
    ]);
  });

  it("says what every section does, since the label alone is a band heading", () => {
    for (const section of CONFIG_SECTIONS) {
      expect(SECTION_TITLE[section]).toMatch(/Harness/);
    }
  });
});

describe("entryKey", () => {
  it("spells the section and the path together", () => {
    expect(entryKey({ section: "shared", path: "CLAUDE.md" })).toBe("shared:CLAUDE.md");
    expect(entryKey({ section: "claude", path: "CLAUDE.md" })).toBe("claude:CLAUDE.md");
  });

  it("tells the same path in different sections apart", () => {
    const keys = new Set(
      CONFIG_SECTIONS.map((section) => entryKey({ section, path: "a.md" })),
    );
    expect(keys.size).toBe(CONFIG_SECTIONS.length);
  });
});

describe("isHarnessSection", () => {
  it("is every section but the shared bag", () => {
    expect(isHarnessSection("shared")).toBe(false);
    expect(isHarnessSection("claude")).toBe(true);
  });

  it("names the Harnesses themselves, in the sections' own order", () => {
    expect(HARNESS_SECTIONS).toEqual([
      "claude",
      "pi",
      "opencode",
      "codex",
      "antigravity",
    ]);
    expect(HARNESS_SECTIONS).toEqual(CONFIG_SECTIONS.filter(isHarnessSection));
  });
});

describe("isUnderKey", () => {
  const dir = entryKey({ section: "shared", path: "skills/tdd" });

  it("takes the key itself and everything beneath it", () => {
    expect(isUnderKey(dir, dir)).toBe(true);
    expect(
      isUnderKey(entryKey({ section: "shared", path: "skills/tdd/SKILL.md" }), dir),
    ).toBe(true);
  });

  it("keeps the separator, so a sibling with a longer name is safe", () => {
    expect(
      isUnderKey(entryKey({ section: "shared", path: "skills/tdd-course" }), dir),
    ).toBe(false);
  });

  it("never reaches into another section", () => {
    expect(
      isUnderKey(entryKey({ section: "claude", path: "skills/tdd/SKILL.md" }), dir),
    ).toBe(false);
    expect(
      isUnderKey(entryKey({ section: "pi", path: "skills/tdd/SKILL.md" }), dir),
    ).toBe(false);
  });
});
