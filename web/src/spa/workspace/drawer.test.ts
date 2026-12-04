import { describe, expect, it } from "vitest";
import { toggleDrawer } from "@/workspace/drawer";

describe("toggleDrawer", () => {
  it("opens a drawer from closed", () => {
    expect(toggleDrawer(null, "sidebar")).toBe("sidebar");
    expect(toggleDrawer(null, "inspector")).toBe("inspector");
    expect(toggleDrawer(null, "notebook")).toBe("notebook");
  });

  it("closes the drawer when its own control is tapped again", () => {
    expect(toggleDrawer("sidebar", "sidebar")).toBeNull();
    expect(toggleDrawer("inspector", "inspector")).toBeNull();
    expect(toggleDrawer("notebook", "notebook")).toBeNull();
  });

  it("switches straight to another drawer — never two open (three values)", () => {
    expect(toggleDrawer("sidebar", "inspector")).toBe("inspector");
    expect(toggleDrawer("inspector", "sidebar")).toBe("sidebar");
    expect(toggleDrawer("notebook", "inspector")).toBe("inspector");
    expect(toggleDrawer("inspector", "notebook")).toBe("notebook");
    expect(toggleDrawer("sidebar", "notebook")).toBe("notebook");
    expect(toggleDrawer("notebook", "sidebar")).toBe("sidebar");
  });
});
