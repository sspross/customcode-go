import { describe, expect, it } from "vitest";
import { shellHeight } from "@/hooks/use-shell-height";

const LAYOUT_H = 815;
const KEYBOARD_UP_VISUAL_H = 520;

describe("shellHeight", () => {
  it("sizes the shell to the shrunken visual viewport while the keyboard is open", () => {
    expect(
      shellHeight({
        visualViewportHeight: KEYBOARD_UP_VISUAL_H,
        layoutHeight: LAYOUT_H,
      }),
    ).toBe(KEYBOARD_UP_VISUAL_H);
  });

  it("returns null with the keyboard closed, so h-dvh governs in Safari and the home-screen app alike", () => {
    expect(
      shellHeight({ visualViewportHeight: LAYOUT_H, layoutHeight: LAYOUT_H }),
    ).toBeNull();
  });

  it("treats a sub-keyboard shrink (chrome jitter) as no keyboard", () => {
    expect(
      shellHeight({ visualViewportHeight: LAYOUT_H - 60, layoutHeight: LAYOUT_H }),
    ).toBeNull();
  });
});
