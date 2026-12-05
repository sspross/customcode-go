import { describe, expect, it } from "vitest";
import {
  MENU_EDGE_GAP_PX,
  MENU_MIN_WIDTH_PX,
  menuPosition,
} from "@/components/ui/menu-position";

const VIEWPORT = { width: 1440, height: 900 };

describe("menuPosition", () => {
  it("leaves a point with room to spare exactly where it was asked for", () => {
    expect(
      menuPosition(400, 300, VIEWPORT.width, VIEWPORT.height, {
        width: 200,
        height: 120,
      }),
    ).toEqual({ left: 400, top: 300 });
  });

  it("pulls a menu back from the right edge by its own width", () => {
    const { left } = menuPosition(1400, 100, VIEWPORT.width, VIEWPORT.height, {
      width: 200,
      height: 120,
    });
    expect(left).toBe(1440 - 200 - MENU_EDGE_GAP_PX);
  });

  it("clamps horizontally off the minimum width before the box is measured", () => {
    const { left, top } = menuPosition(330, 88, 390, 844, null);
    expect(left).toBe(390 - MENU_MIN_WIDTH_PX - MENU_EDGE_GAP_PX);
    expect(top).toBe(88);
  });

  it("lifts a menu that would run off the bottom, once it has been measured", () => {
    const { top } = menuPosition(100, 840, 390, 844, { width: 160, height: 120 });
    expect(top).toBe(844 - 120 - MENU_EDGE_GAP_PX);
  });

  it("pins a menu too big for the viewport to the top-left gap", () => {
    expect(menuPosition(10, 10, 200, 200, { width: 300, height: 400 })).toEqual({
      left: MENU_EDGE_GAP_PX,
      top: MENU_EDGE_GAP_PX,
    });
  });

  it("never returns a negative offset for a point off-screen", () => {
    const { left, top } = menuPosition(-50, -50, VIEWPORT.width, VIEWPORT.height, {
      width: 160,
      height: 100,
    });
    expect(left).toBe(MENU_EDGE_GAP_PX);
    expect(top).toBe(MENU_EDGE_GAP_PX);
  });
});
