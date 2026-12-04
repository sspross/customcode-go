import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import {
  CTRL_GOES_TO_THE_SHELL_NOTE,
  SHORTCUT_REFERENCE,
  ShortcutsModal,
} from "@/workspace/shortcuts-modal";

const CTRL = "⌃";

function render(version?: string): string {
  return renderToStaticMarkup(
    createElement(ShortcutsModal, { onClose: () => {}, version }),
  );
}

function textOf(markup: string): string {
  return markup.replace(/<[^>]*>/g, "");
}

function occurrences(haystack: string, needle: string): number {
  return haystack.split(needle).length - 1;
}

describe("ShortcutsModal", () => {
  it("renders without a DOM", () => {
    expect(() => render()).not.toThrow();
    expect(render()).toContain("Keyboard shortcuts");
  });

  it("shows every advertised binding and its meaning", () => {
    const markup = render();
    for (const row of SHORTCUT_REFERENCE) {
      expect(markup, `missing keys: ${row.keys}`).toContain(row.keys);
      expect(markup, `missing meaning: ${row.meaning}`).toContain(row.meaning);
    }
  });

  it("closes with the rule that Ctrl belongs to the shell", () => {
    expect(render()).toContain(CTRL_GOES_TO_THE_SHELL_NOTE);
    expect(CTRL_GOES_TO_THE_SHELL_NOTE).toContain(CTRL);
  });

  it("shows the customcode version at its foot when given one", () => {
    const text = textOf(render("abc1234")).trimEnd();
    expect(text.endsWith("◧ customcode abc1234")).toBe(true);
  });

  it("styles the mark and the version like the old identity", () => {
    const markup = render("abc1234");
    expect(markup).toContain('<span class="text-primary-edge">◧</span>');
    expect(markup).toContain('<span class="text-faint">abc1234</span>');
  });

  it("shows no version foot without a version", () => {
    expect(textOf(render())).not.toContain("customcode");
  });
});

describe("SHORTCUT_REFERENCE", () => {
  it("advertises no ⌃ or ⌥ chord — every binding is ⌘-based or Esc", () => {
    for (const row of SHORTCUT_REFERENCE) {
      expect(row.keys, `${row.keys} advertises a Ctrl chord`).not.toContain(CTRL);
      expect(row.keys, `${row.keys} advertises an Option chord`).not.toContain("⌥");
      expect(row.keys === "Esc" || row.keys.includes("⌘"), `${row.keys}`).toBe(true);
    }
  });

  it("puts ⌃ on the page only in the shell note", () => {
    expect(occurrences(render(), CTRL)).toBe(
      occurrences(CTRL_GOES_TO_THE_SHELL_NOTE, CTRL),
    );
  });

  it("lists each chord once", () => {
    const keys = SHORTCUT_REFERENCE.map((row) => row.keys);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("writes no apostrophe, which React would render as an entity the verbatim match misses", () => {
    for (const row of SHORTCUT_REFERENCE) {
      expect(`${row.keys}${row.meaning}`).not.toContain("'");
    }
    expect(CTRL_GOES_TO_THE_SHELL_NOTE).not.toContain("'");
  });
});
