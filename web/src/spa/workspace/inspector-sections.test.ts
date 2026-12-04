import { describe, expect, it } from "vitest";
import { parseCollapsed, sectionStorageKey } from "@/workspace/inspector-sections";

describe("sectionStorageKey", () => {
  it("namespaces the flag per section", () => {
    expect(sectionStorageKey("machine")).toBe("customcode.inspector.section.machine");
    expect(sectionStorageKey("git")).toBe("customcode.inspector.section.git");
    expect(sectionStorageKey("github")).toBe("customcode.inspector.section.github");
    expect(sectionStorageKey("claude")).toBe("customcode.inspector.section.claude");
    expect(sectionStorageKey("parcels")).toBe("customcode.inspector.section.parcels");
  });
});

describe("parseCollapsed", () => {
  it('reads the literal "1" as collapsed', () => {
    expect(parseCollapsed("1")).toBe(true);
  });

  it("defaults to expanded for an empty slot", () => {
    expect(parseCollapsed(null)).toBe(false);
  });

  it('reads a stored "0" as expanded', () => {
    expect(parseCollapsed("0")).toBe(false);
  });

  it("reads garbage as expanded rather than throwing", () => {
    expect(parseCollapsed("yes")).toBe(false);
  });

  it("falls back to the section default for an empty slot", () => {
    expect(parseCollapsed(null, true)).toBe(true);
    expect(parseCollapsed("yes", true)).toBe(true);
  });

  it("lets an explicit stored flag win over the default either way", () => {
    expect(parseCollapsed("0", true)).toBe(false);
    expect(parseCollapsed("1", false)).toBe(true);
  });
});
