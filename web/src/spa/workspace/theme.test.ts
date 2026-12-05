import { describe, expect, it } from "vitest";
import {
  isThemeMode,
  modeGlyph,
  modeLabel,
  nextMode,
  normalizeMode,
  resolveTheme,
  THEME_MODES,
  THEME_STORAGE_KEY,
} from "@/workspace/theme";
import basePage from "../../../../internal/web/base.html?raw";

describe("isThemeMode", () => {
  it("accepts the three valid modes", () => {
    expect(isThemeMode("system")).toBe(true);
    expect(isThemeMode("light")).toBe(true);
    expect(isThemeMode("dark")).toBe(true);
  });
  it("rejects anything else", () => {
    expect(isThemeMode("")).toBe(false);
    expect(isThemeMode("System")).toBe(false);
    expect(isThemeMode(null)).toBe(false);
    expect(isThemeMode(undefined)).toBe(false);
    expect(isThemeMode(1)).toBe(false);
  });
});

describe("normalizeMode", () => {
  it("passes through valid modes", () => {
    expect(normalizeMode("light")).toBe("light");
    expect(normalizeMode("dark")).toBe("dark");
    expect(normalizeMode("system")).toBe("system");
  });
  it("defaults to system for absent or corrupt values", () => {
    expect(normalizeMode(null)).toBe("system");
    expect(normalizeMode(undefined)).toBe("system");
    expect(normalizeMode("")).toBe("system");
    expect(normalizeMode("nonsense")).toBe("system");
  });
});

describe("nextMode", () => {
  it("cycles system → light → dark → system", () => {
    expect(nextMode("system")).toBe("light");
    expect(nextMode("light")).toBe("dark");
    expect(nextMode("dark")).toBe("system");
  });
  it("walks the full cycle back to the start", () => {
    let mode = THEME_MODES[0];
    for (let i = 0; i < THEME_MODES.length; i++) mode = nextMode(mode);
    expect(mode).toBe(THEME_MODES[0]);
  });
});

describe("resolveTheme", () => {
  it("pins light/dark regardless of the OS preference", () => {
    expect(resolveTheme("light", true)).toBe("light");
    expect(resolveTheme("light", false)).toBe("light");
    expect(resolveTheme("dark", true)).toBe("dark");
    expect(resolveTheme("dark", false)).toBe("dark");
  });
  it("follows the OS preference for system", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
  });
});

describe("labels + glyphs", () => {
  it("names each mode", () => {
    expect(modeLabel("system")).toBe("System");
    expect(modeLabel("light")).toBe("Light");
    expect(modeLabel("dark")).toBe("Dark");
  });
  it("gives each mode a distinct glyph", () => {
    const glyphs = new Set(THEME_MODES.map(modeGlyph));
    expect(glyphs.size).toBe(THEME_MODES.length);
  });
});

it("persists under a stable, namespaced key", () => {
  expect(THEME_STORAGE_KEY).toBe("customcode.theme");
});

describe("the pre-paint stamp in internal/web/base.html", () => {
  it("reads the storage key this module writes", () => {
    expect(basePage).toContain(`localStorage.getItem("${THEME_STORAGE_KEY}")`);
  });

  it("accepts exactly the modes normalizeMode accepts", () => {
    for (const mode of THEME_MODES) expect(basePage).toContain(`raw === "${mode}"`);
    expect(basePage.match(/raw === "/g)).toHaveLength(THEME_MODES.length);
  });
});
