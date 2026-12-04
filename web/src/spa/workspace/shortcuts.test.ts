import { describe, expect, it } from "vitest";
import { matchShortcut, type ShortcutChord } from "./shortcuts";

const MACOS_OPTION_W_KEY = "∑";
const MACOS_OPTION_M_KEY = "µ";
const MACOS_OPTION_N_KEY = "Dead";

const chord = (
  code: string,
  modifiers: Partial<ShortcutChord> = {},
  key: string = code,
): ShortcutChord => ({
  key,
  code,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...modifiers,
});

const arrow =
  (name: "ArrowLeft" | "ArrowRight" | "ArrowUp" | "ArrowDown") =>
  (modifiers: Partial<ShortcutChord> = {}) =>
    chord(name, modifiers, name);

describe("matchShortcut — the ⌘ bindings", () => {
  it("splits the focused pane on ⌘D and ⇧⌘D", () => {
    expect(matchShortcut(chord("KeyD", { metaKey: true }))).toEqual({
      kind: "split",
      direction: "vertical",
    });
    expect(matchShortcut(chord("KeyD", { metaKey: true, shiftKey: true }))).toEqual({
      kind: "split",
      direction: "horizontal",
    });
  });

  it("has no focus-move binding — ⌘⌥ arrows never match, shifted or not", () => {
    for (const key of ["ArrowRight", "ArrowDown", "ArrowLeft", "ArrowUp"] as const) {
      expect(matchShortcut(arrow(key)({ metaKey: true, altKey: true }))).toBeNull();
      expect(
        matchShortcut(arrow(key)({ metaKey: true, altKey: true, shiftKey: true })),
      ).toBeNull();
    }
  });

  it("has no panel binding — ⌘B and ⌘⇧B never match, so ⌘B reaches the shell", () => {
    expect(matchShortcut(chord("KeyB", { metaKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyB", { metaKey: true, shiftKey: true }))).toBeNull();
  });

  it("opens the Project in desktop VS Code over the editor tunnel on ⌘O", () => {
    expect(matchShortcut(chord("KeyO", { metaKey: true }))).toEqual({
      kind: "openEditor",
    });
  });
});

describe("matchShortcut — ⌃ always reaches the PTY", () => {
  it("returns null for every ⌃ twin of a ⌘ binding", () => {
    expect(matchShortcut(chord("KeyD", { ctrlKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyD", { ctrlKey: true, shiftKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyB", { ctrlKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyB", { ctrlKey: true, shiftKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyO", { ctrlKey: true }))).toBeNull();
    const mod = { ctrlKey: true, altKey: true };
    expect(matchShortcut(arrow("ArrowRight")(mod))).toBeNull();
    expect(matchShortcut(arrow("ArrowLeft")(mod))).toBeNull();
    expect(matchShortcut(arrow("ArrowUp")(mod))).toBeNull();
    expect(matchShortcut(arrow("ArrowDown")(mod))).toBeNull();
  });

  it("returns null for ⌃1…9, so the shell's own ⌃-digit chords survive", () => {
    for (let digit = 1; digit <= 9; digit++) {
      expect(
        matchShortcut(chord(`Digit${digit}`, { ctrlKey: true }, String(digit))),
      ).toBeNull();
    }
  });

  it("returns null when ⌃ is held *alongside* ⌘ — Ctrl wins, no exceptions", () => {
    const both = { metaKey: true, ctrlKey: true };
    expect(matchShortcut(chord("KeyD", both))).toBeNull();
    expect(matchShortcut(chord("KeyB", both))).toBeNull();
    expect(matchShortcut(chord("KeyO", both))).toBeNull();
    expect(matchShortcut(arrow("ArrowRight")({ ...both, altKey: true }))).toBeNull();
  });

  it("returns null for ⌃⌥ letter chords too", () => {
    for (const code of ["KeyW", "KeyM", "KeyN"]) {
      expect(matchShortcut(chord(code, { ctrlKey: true, altKey: true }))).toBeNull();
    }
  });
});

describe("matchShortcut — project switching is gone", () => {
  it("returns null for ⌘1…9 and ⌃1…9 alike", () => {
    for (let digit = 1; digit <= 9; digit++) {
      expect(
        matchShortcut(chord(`Digit${digit}`, { metaKey: true }, String(digit))),
      ).toBeNull();
      expect(
        matchShortcut(chord(`Digit${digit}`, { ctrlKey: true }, String(digit))),
      ).toBeNull();
    }
  });
});

describe("matchShortcut — there is no ⌥ layer", () => {
  it("leaves ⌥W, ⌥M and ⌥N alone — close, minify and the Notebook are click-only", () => {
    expect(
      matchShortcut(chord("KeyW", { altKey: true }, MACOS_OPTION_W_KEY)),
    ).toBeNull();
    expect(
      matchShortcut(chord("KeyM", { altKey: true }, MACOS_OPTION_M_KEY)),
    ).toBeNull();
    expect(
      matchShortcut(chord("KeyN", { altKey: true }, MACOS_OPTION_N_KEY)),
    ).toBeNull();
  });

  it("leaves bare ⌥ arrows to the shell for word-wise cursor movement", () => {
    const mod = { altKey: true };
    expect(matchShortcut(arrow("ArrowLeft")(mod))).toBeNull();
    expect(matchShortcut(arrow("ArrowRight")(mod))).toBeNull();
  });

  it("leaves the ⌘⌥ forms of those letters alone too", () => {
    expect(matchShortcut(chord("KeyW", { metaKey: true, altKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyM", { metaKey: true, altKey: true }))).toBeNull();
    expect(matchShortcut(chord("KeyN", { metaKey: true, altKey: true }))).toBeNull();
  });
});

describe("matchShortcut — everything else falls through", () => {
  it("returns null for unmodified keys", () => {
    expect(matchShortcut(chord("KeyD", {}, "d"))).toBeNull();
    expect(matchShortcut(chord("KeyB", {}, "b"))).toBeNull();
    expect(matchShortcut(arrow("ArrowLeft")())).toBeNull();
    expect(matchShortcut(chord("Enter", {}, "Enter"))).toBeNull();
  });

  it("returns null for ⌘ chords the workspace does not bind", () => {
    expect(matchShortcut(chord("KeyS", { metaKey: true }, "s"))).toBeNull();
    expect(
      matchShortcut(chord("KeyO", { metaKey: true, shiftKey: true }, "O")),
    ).toBeNull();
    expect(
      matchShortcut(chord("KeyO", { metaKey: true, altKey: true }, "ø")),
    ).toBeNull();
  });
});
