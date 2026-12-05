import { describe, expect, it } from "vitest";
import {
  keepsFocusOnFocusOut,
  type PaneFocusState,
  paneFocusLook,
  paneFocusState,
} from "./pane-focus";

describe("paneFocusState", () => {
  it("reads typing when the selected pane holds real keyboard focus", () => {
    expect(paneFocusState(true, true)).toBe("typing");
  });

  it("reads armed when the selected pane has lost keyboard focus", () => {
    expect(paneFocusState(true, false)).toBe("armed");
  });

  it("reads idle for a sibling with neither selection nor focus", () => {
    expect(paneFocusState(false, false)).toBe("idle");
  });

  it("follows real focus over app state when the two disagree", () => {
    expect(paneFocusState(false, true)).toBe("typing");
  });
});

describe("paneFocusLook", () => {
  const states: PaneFocusState[] = ["typing", "armed", "idle"];

  it("wears the accent on both selected states, full strength only while typing", () => {
    expect(paneFocusLook("typing").ring).toContain("ring-primary-edge/70");
    expect(paneFocusLook("armed").ring).toContain("ring-primary-edge/35");
    expect(paneFocusLook("idle").ring).toBe("");
  });

  it("keeps a ring in the same pixels for the armed pane, so the fade reads", () => {
    expect(paneFocusLook("armed").ring).toContain("ring-1");
  });

  it("never grows the pane: every ring is inset", () => {
    for (const state of states) {
      const { ring } = paneFocusLook(state);
      if (ring) expect(ring).toContain("ring-inset");
    }
  });

  it("dims only the idle sibling — the selected pane keeps full brightness", () => {
    expect(paneFocusLook("idle").dimmed).toBe(true);
    expect(paneFocusLook("armed").dimmed).toBe(false);
    expect(paneFocusLook("typing").dimmed).toBe(false);
  });

  it("lights the header for the selected pane in both its states, never for a sibling", () => {
    expect(paneFocusLook("typing").headerWash).toBe("bg-header-focus");
    expect(paneFocusLook("armed").headerWash).toBe("bg-header-focus");
    expect(paneFocusLook("idle").headerWash).toBe("bg-surface");
    expect(paneFocusLook("typing").headerLabel).toBe("text-foreground");
    expect(paneFocusLook("armed").headerLabel).toBe("text-foreground");
    expect(paneFocusLook("idle").headerLabel).toBe("text-header-idle");
    const tint = (state: PaneFocusState): number =>
      Number.parseInt(paneFocusLook(state).headerTintAlpha, 16);
    expect(tint("typing")).toBeGreaterThan(tint("armed"));
    expect(tint("armed")).toBeGreaterThan(tint("idle"));
  });
});

describe("keepsFocusOnFocusOut", () => {
  const inside = { nodeType: 1 } as unknown as Node;
  const outside = { nodeType: 1 } as unknown as Node;
  const isInsideTerminal = (node: Node): boolean => node === inside;

  it("holds the ring when focus moves between the terminal's own nodes", () => {
    expect(keepsFocusOnFocusOut(inside, isInsideTerminal)).toBe(true);
  });

  it("drops it when focus lands elsewhere on the page", () => {
    expect(keepsFocusOnFocusOut(outside, isInsideTerminal)).toBe(false);
  });

  it("drops it when focus goes nowhere (null relatedTarget, e.g. window blur)", () => {
    expect(keepsFocusOnFocusOut(null, isInsideTerminal)).toBe(false);
  });

  it("drops it for a non-Node target, which can never be inside the DOM", () => {
    const windowish = {} as EventTarget;
    expect(keepsFocusOnFocusOut(windowish, isInsideTerminal)).toBe(false);
  });
});
