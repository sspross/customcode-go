import { describe, expect, it } from "vitest";
import {
  CODE_HIGHLIGHT_SPEC,
  CODE_THEME_SPEC,
  configDirHighlightStyle,
} from "@/workspace/config-dir-code-theme";

function themeDeclarations(): string[] {
  return Object.entries(CODE_THEME_SPEC).flatMap(([selector, block]) =>
    Object.entries(block).map(([prop, value]) => `${selector} { ${prop}: ${value} }`),
  );
}

function highlightDeclarations(): string[] {
  return CODE_HIGHLIGHT_SPEC.flatMap((spec, index) =>
    Object.entries(spec)
      .filter(([prop]) => prop !== "tag")
      .map(([prop, value]) => `spec[${index}] { ${prop}: ${String(value)} }`),
  );
}

const RAW_COLOUR = /#|\brgba?\(|\bhsla?\(|\boklch\(|\bcolor\(/;

describe("the code editor's theme is tokens only", () => {
  it("writes no colour literal into the frame", () => {
    const raw = themeDeclarations().filter((decl) => RAW_COLOUR.test(decl));
    expect(raw).toEqual([]);
  });

  it("writes no colour literal into the syntax styles", () => {
    const raw = highlightDeclarations().filter((decl) => RAW_COLOUR.test(decl));
    expect(raw).toEqual([]);
  });

  it("emits no colour literal in the CSS CodeMirror actually installs", () => {
    const css = configDirHighlightStyle.module?.getRules() ?? "";
    expect(css).not.toBe("");
    expect(css).not.toMatch(RAW_COLOUR);
  });

  it("reaches colour only through the semantic palette", () => {
    const paints = /color$/i;
    const noPaint = /^(none|transparent|inherit|currentColor)$/;
    const declarations: [string, string][] = [
      ...Object.entries(CODE_THEME_SPEC).flatMap(([selector, block]) =>
        Object.entries(block).map(
          ([prop, value]) => [`${selector} ${prop}`, value] as [string, string],
        ),
      ),
      ...CODE_HIGHLIGHT_SPEC.flatMap((spec, index) =>
        Object.entries(spec)
          .filter(([prop]) => prop !== "tag")
          .map(
            ([prop, value]) =>
              [`spec[${index}] ${prop}`, String(value)] as [string, string],
          ),
      ),
    ];
    const painting = declarations.filter(([name]) => paints.test(name));
    expect(painting.length).toBeGreaterThan(0);
    for (const [name, value] of painting) {
      expect(
        /var\(--[a-z-]+\)/.test(value) || noPaint.test(value),
        `${name}: ${value}`,
      ).toBe(true);
    }
  });
});
