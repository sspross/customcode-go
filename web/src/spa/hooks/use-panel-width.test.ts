import { describe, expect, it } from "vitest";
import {
  clampWidth,
  nextWidthFromDrag,
  panelStorageKey,
  parseStoredWidth,
} from "@/hooks/use-panel-width";

describe("clampWidth", () => {
  it("passes a width already inside the band through", () => {
    expect(clampWidth(264, 200, 440)).toBe(264);
  });

  it("clamps below the minimum up", () => {
    expect(clampWidth(120, 200, 440)).toBe(200);
  });

  it("clamps above the maximum down", () => {
    expect(clampWidth(999, 200, 440)).toBe(440);
  });
});

describe("panelStorageKey", () => {
  it("namespaces the key under customcode.panel", () => {
    expect(panelStorageKey("sidebar")).toBe("customcode.panel.sidebar");
    expect(panelStorageKey("inspector")).toBe("customcode.panel.inspector");
  });
});

describe("nextWidthFromDrag", () => {
  const band = { minWidth: 200, maxWidth: 440 };

  it("grows an end-edge handle as the pointer travels right", () => {
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: 540,
        edge: "end",
        ...band,
      }),
    ).toBe(304);
  });

  it("shrinks an end-edge handle as the pointer travels left", () => {
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: 460,
        edge: "end",
        ...band,
      }),
    ).toBe(224);
  });

  it("shrinks a start-edge handle as the pointer travels right (a right panel)", () => {
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: 540,
        edge: "start",
        ...band,
      }),
    ).toBe(224);
  });

  it("grows a start-edge handle as the pointer travels left", () => {
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: 460,
        edge: "start",
        ...band,
      }),
    ).toBe(304);
  });

  it("clamps the dragged width to the band's edges", () => {
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: 5000,
        edge: "end",
        ...band,
      }),
    ).toBe(440);
    expect(
      nextWidthFromDrag({
        startWidth: 264,
        startPointerX: 500,
        pointerX: -5000,
        edge: "end",
        ...band,
      }),
    ).toBe(200);
  });
});

describe("parseStoredWidth", () => {
  it("returns a clamped number for a stored value", () => {
    expect(parseStoredWidth("300", 200, 440)).toBe(300);
    expect(parseStoredWidth("999", 200, 440)).toBe(440);
    expect(parseStoredWidth("10", 200, 440)).toBe(200);
  });

  it("returns null for an empty slot", () => {
    expect(parseStoredWidth(null, 200, 440)).toBeNull();
  });

  it("returns null for non-numeric garbage", () => {
    expect(parseStoredWidth("wide", 200, 440)).toBeNull();
    expect(parseStoredWidth("", 200, 440)).toBeNull();
  });
});
