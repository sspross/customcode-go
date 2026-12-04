import { describe, expect, it, vi } from "vitest";
import { MOBILE_MIN_WIDTH_PX } from "@/workspace/breakpoints";

interface FileReader {
  readFileSync(path: URL, encoding: "utf8"): string;
}

const { readFileSync } = await vi.importActual<FileReader>("node:fs");
const indexCss = readFileSync(new URL("../index.css", import.meta.url), "utf8");

describe("the mobile boundary", () => {
  it("is the width Tailwind's md: variants switch at", () => {
    expect(indexCss).toContain(`--breakpoint-md: ${MOBILE_MIN_WIDTH_PX}px;`);
  });

  it("is the width below which index.css turns the side panels into drawers", () => {
    const drawerRule = /@media \(width < (\d+)px\) \{[^{}]*aside\[data-drawer\]/.exec(
      indexCss,
    );
    expect(drawerRule?.[1]).toBe(String(MOBILE_MIN_WIDTH_PX));
  });
});
