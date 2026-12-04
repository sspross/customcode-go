import { describe, expect, it } from "vitest";
import { languageForPath, wrapsLines } from "@/workspace/config-dir-language";
import ownSource from "@/workspace/config-dir-language.ts?raw";

describe("the module itself", () => {
  it("imports nothing, so the status bar reads a language without the CodeMirror chunk", () => {
    expect(ownSource).not.toMatch(/^import /m);
  });
});

describe("languageForPath", () => {
  it("names the three languages the Config Dir actually holds", () => {
    expect(languageForPath("CLAUDE.md")).toBe("markdown");
    expect(languageForPath("skills/mp-tdd/SKILL.md")).toBe("markdown");
    expect(languageForPath("settings.json")).toBe("json");
    expect(languageForPath("statusline.py")).toBe("python");
  });

  it("reads a second Harness's files by the same extensions", () => {
    expect(languageForPath("AGENTS.md")).toBe("markdown");
    expect(languageForPath("APPEND_SYSTEM.md")).toBe("markdown");
  });

  it("is case-insensitive about the extension", () => {
    expect(languageForPath("README.MD")).toBe("markdown");
    expect(languageForPath("Settings.JSON")).toBe("json");
  });

  it("falls back to plain text for anything else", () => {
    expect(languageForPath("hooks/on-start.sh")).toBe("plain text");
    expect(languageForPath("LICENSE")).toBe("plain text");
    expect(languageForPath(".gitignore")).toBe("plain text");
    expect(languageForPath("skills/mine/notes")).toBe("plain text");
    expect(languageForPath(null)).toBe("plain text");
  });

  it("reads the extension of the basename, not of a directory", () => {
    expect(languageForPath("skills/a.py/SKILL.md")).toBe("markdown");
    expect(languageForPath("skills/a.md/run")).toBe("plain text");
  });
});

describe("wrapsLines", () => {
  it("wraps prose and only prose", () => {
    expect(wrapsLines("markdown")).toBe(true);
    expect(wrapsLines("json")).toBe(false);
    expect(wrapsLines("python")).toBe(false);
    expect(wrapsLines("plain text")).toBe(false);
  });

  it("wraps everything when forced — the full-screen layer below 900px", () => {
    expect(wrapsLines("markdown", true)).toBe(true);
    expect(wrapsLines("json", true)).toBe(true);
    expect(wrapsLines("python", true)).toBe(true);
    expect(wrapsLines("plain text", true)).toBe(true);
  });

  it("is the default-off shape everywhere else", () => {
    expect(wrapsLines("python", false)).toBe(false);
  });
});
