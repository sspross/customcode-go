import { expect, it, vi } from "vitest";

interface FileReader {
  readFileSync(path: URL, encoding: "utf8"): string;
}

const { readFileSync } = await vi.importActual<FileReader>("node:fs");
const indexCss = readFileSync(new URL("../index.css", import.meta.url), "utf8");

const coverRule =
  /@media \(pointer: coarse\) \{\s*body::before \{([^{}]*)\}/.exec(indexCss)?.[1] ?? "";

it("covers the top inset on touch devices with a fixed, full-width box", () => {
  expect(coverRule).toContain("position: fixed;");
  expect(coverRule).toContain("inset: 0 0 auto 0;");
  expect(coverRule).toContain("height: var(--shell-top);");
});

it("paints the cover solid, so iOS extends its colour instead of blurring", () => {
  expect(coverRule).toContain("background: var(--background);");
});

it("keeps the cover hit-testable and unfiltered, or WebKit ignores it", () => {
  expect(coverRule).not.toContain("pointer-events");
  expect(coverRule).not.toContain("backdrop-filter");
  expect(coverRule).not.toContain("opacity");
});

it("reaches past the inset, where WebKit hit-tests, and only where there is an inset", () => {
  expect(indexCss).toContain(
    "--shell-top: calc(var(--safe-area-top) + min(12px, var(--safe-area-top) * 1000));",
  );
});
