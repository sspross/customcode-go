import { describe, expect, it } from "vitest";
import { type KeyChord, overrideKeySequence } from "./keys";

const chord = (key: string, modifiers: Partial<KeyChord> = {}): KeyChord => ({
  key,
  shiftKey: false,
  ctrlKey: false,
  altKey: false,
  metaKey: false,
  ...modifiers,
});

describe("overrideKeySequence", () => {
  it("sends ESC CR for Shift+Enter, so Claude Code opens a new line", () => {
    expect(overrideKeySequence(chord("Enter", { shiftKey: true }))).toBe("\x1b\r");
  });

  it("sends CSI Z for Shift+Tab, so Claude Code cycles its mode", () => {
    expect(overrideKeySequence(chord("Tab", { shiftKey: true }))).toBe("\x1b[Z");
  });

  it("leaves unmodified Enter and Tab to ghostty-web", () => {
    expect(overrideKeySequence(chord("Enter"))).toBeNull();
    expect(overrideKeySequence(chord("Tab"))).toBeNull();
  });

  it("leaves every other Shift chord to ghostty-web", () => {
    expect(overrideKeySequence(chord("A", { shiftKey: true }))).toBeNull();
    expect(overrideKeySequence(chord("ArrowUp", { shiftKey: true }))).toBeNull();
  });

  it("leaves Enter and Tab alone when another modifier is held", () => {
    for (const modifier of ["ctrlKey", "altKey", "metaKey"] as const) {
      expect(
        overrideKeySequence(chord("Enter", { shiftKey: true, [modifier]: true })),
      ).toBeNull();
      expect(
        overrideKeySequence(chord("Tab", { shiftKey: true, [modifier]: true })),
      ).toBeNull();
    }
  });
});
