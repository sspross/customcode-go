import { describe, expect, it } from "vitest";
import {
  type DraftMap,
  dirtyKeys,
  dropDraft,
  dropDraftsUnder,
  isDirty,
  NO_DRAFTS,
  putDraft,
  takeDraft,
} from "@/workspace/config-dir-draft";
import { entryKey } from "@/workspace/config-section";

const draftsOf = (entries: Record<string, string>): DraftMap =>
  new Map(Object.entries(entries));

describe("putDraft", () => {
  it("parks text that differs from what is stored", () => {
    const drafts = putDraft(NO_DRAFTS, "CLAUDE.md", "edited", "stored");
    expect(takeDraft(drafts, "CLAUDE.md")).toBe("edited");
  });

  it("drops the draft when the text is back to what is stored", () => {
    const typed = putDraft(NO_DRAFTS, "CLAUDE.md", "edited", "stored");
    const undone = putDraft(typed, "CLAUDE.md", "stored", "stored");
    expect(takeDraft(undone, "CLAUDE.md")).toBeUndefined();
    expect(isDirty(undone, "CLAUDE.md")).toBe(false);
  });

  it("keeps other paths' drafts, so switching files never costs one", () => {
    const drafts = putDraft(
      putDraft(NO_DRAFTS, "CLAUDE.md", "a", "stored"),
      "settings.json",
      "b",
      "stored",
    );
    expect(takeDraft(drafts, "CLAUDE.md")).toBe("a");
    expect(takeDraft(drafts, "settings.json")).toBe("b");
  });

  it("never mutates the map it was given", () => {
    const before = NO_DRAFTS;
    putDraft(before, "CLAUDE.md", "edited", "stored");
    expect(before.size).toBe(0);
  });

  it("returns the same map when nothing changed", () => {
    const drafts = putDraft(NO_DRAFTS, "CLAUDE.md", "edited", "stored");
    expect(putDraft(drafts, "CLAUDE.md", "edited", "stored")).toBe(drafts);
  });

  it("holds an empty draft, which is a real edit of a non-empty file", () => {
    const drafts = putDraft(NO_DRAFTS, "CLAUDE.md", "", "stored");
    expect(takeDraft(drafts, "CLAUDE.md")).toBe("");
    expect(isDirty(drafts, "CLAUDE.md")).toBe(true);
  });
});

describe("takeDraft", () => {
  it("reads without removing — an open file keeps its dot", () => {
    const drafts = draftsOf({ "CLAUDE.md": "edited" });
    expect(takeDraft(drafts, "CLAUDE.md")).toBe("edited");
    expect(dirtyKeys(drafts).has("CLAUDE.md")).toBe(true);
  });

  it("is undefined for a clean path and for nothing open", () => {
    const drafts = draftsOf({ "CLAUDE.md": "edited" });
    expect(takeDraft(drafts, "settings.json")).toBeUndefined();
    expect(takeDraft(drafts, null)).toBeUndefined();
  });
});

describe("dropDraft", () => {
  it("forgets one path — what a save leaves behind", () => {
    const drafts = dropDraft(draftsOf({ "CLAUDE.md": "a", "x.md": "b" }), "CLAUDE.md");
    expect(isDirty(drafts, "CLAUDE.md")).toBe(false);
    expect(isDirty(drafts, "x.md")).toBe(true);
  });

  it("is a no-op for a path with no draft", () => {
    const drafts = draftsOf({ "CLAUDE.md": "a" });
    expect(dropDraft(drafts, "settings.json")).toBe(drafts);
    expect(dropDraft(drafts, null)).toBe(drafts);
  });
});

describe("dropDraftsUnder", () => {
  it("takes everything beneath a deleted directory", () => {
    const drafts = dropDraftsUnder(
      draftsOf({
        "skills/mp-tdd/SKILL.md": "a",
        "skills/mp-tdd/notes.md": "b",
        "skills/other/SKILL.md": "c",
        "skills/mp-tdd-extra.md": "d",
      }),
      "skills/mp-tdd",
    );
    expect([...dirtyKeys(drafts)].sort()).toEqual([
      "skills/mp-tdd-extra.md",
      "skills/other/SKILL.md",
    ]);
  });

  it("takes the path itself when it is a file", () => {
    const drafts = dropDraftsUnder(draftsOf({ "CLAUDE.md": "a" }), "CLAUDE.md");
    expect(drafts.size).toBe(0);
  });

  it("is a no-op when nothing beneath it is dirty", () => {
    const drafts = draftsOf({ "CLAUDE.md": "a" });
    expect(dropDraftsUnder(drafts, "skills")).toBe(drafts);
  });

  it("leaves the other section's identically named directory alone", () => {
    const drafts = dropDraftsUnder(
      draftsOf({
        [entryKey({ section: "shared", path: "skills/mine/SKILL.md" })]: "a",
        [entryKey({ section: "claude", path: "skills/mine/SKILL.md" })]: "b",
      }),
      entryKey({ section: "shared", path: "skills/mine" }),
    );
    expect([...dirtyKeys(drafts)]).toEqual(["claude:skills/mine/SKILL.md"]);
  });
});

describe("dirtyKeys / isDirty", () => {
  it("names exactly the paths with unsaved work", () => {
    const drafts = draftsOf({ "CLAUDE.md": "a", "settings.json": "b" });
    expect(dirtyKeys(drafts)).toEqual(new Set(["CLAUDE.md", "settings.json"]));
    expect(isDirty(drafts, "CLAUDE.md")).toBe(true);
    expect(isDirty(drafts, "statusline.py")).toBe(false);
    expect(isDirty(drafts, null)).toBe(false);
  });

  it("hands out a set that cannot write back into the map", () => {
    const drafts = draftsOf({ "CLAUDE.md": "a" });
    const paths = dirtyKeys(drafts) as Set<string>;
    paths.delete("CLAUDE.md");
    expect(isDirty(drafts, "CLAUDE.md")).toBe(true);
  });
});
