import { describe, expect, it } from "vitest";
import {
  CONTEXT_GREEN,
  CONTEXT_ORANGE,
  CONTEXT_RED,
  clampPercent,
  contextColor,
  contextFillPercent,
  contextLabel,
  contextReading,
  contextTickPercents,
  contextWindowTokens,
  DEFAULT_WINDOW_TOKENS,
  formatTokens,
  WINDOW_CALM,
  WINDOW_ORANGE,
  WINDOW_RED,
  windowColor,
} from "./meter-logic";

describe("contextColor", () => {
  it("stays green just below the 120k warning boundary", () => {
    expect(contextColor(119_999)).toBe(CONTEXT_GREEN);
  });

  it("turns orange exactly at 120k", () => {
    expect(contextColor(120_000)).toBe(CONTEXT_ORANGE);
    expect(contextColor(179_999)).toBe(CONTEXT_ORANGE);
  });

  it("turns red exactly at 180k", () => {
    expect(contextColor(180_000)).toBe(CONTEXT_RED);
    expect(contextColor(500_000)).toBe(CONTEXT_RED);
  });
});

describe("windowColor", () => {
  it("stays calm below 70%", () => {
    expect(windowColor(0)).toBe(WINDOW_CALM);
    expect(windowColor(69.9)).toBe(WINDOW_CALM);
  });

  it("turns orange from 70% up to 90%", () => {
    expect(windowColor(70)).toBe(WINDOW_ORANGE);
    expect(windowColor(89.9)).toBe(WINDOW_ORANGE);
  });

  it("turns red at or above 90%", () => {
    expect(windowColor(90)).toBe(WINDOW_RED);
    expect(windowColor(100)).toBe(WINDOW_RED);
  });
});

describe("clampPercent", () => {
  it("clamps to the drawable [0, 100] range", () => {
    expect(clampPercent(-5)).toBe(0);
    expect(clampPercent(150)).toBe(100);
    expect(clampPercent(42.5)).toBe(42.5);
  });

  it("reads a NaN as empty rather than drawing garbage", () => {
    expect(clampPercent(Number.NaN)).toBe(0);
  });
});

describe("contextWindowTokens", () => {
  it("prefers the model id's [1m] hint over anything derivable", () => {
    expect(
      contextWindowTokens("claude-opus-4-8[1m]", {
        total_input_tokens: 85_000,
        used_percentage: 42,
      }),
    ).toBe(1_000_000);
  });

  it("derives the window from tokens and percentage, snapped to a known size", () => {
    expect(
      contextWindowTokens("claude-opus-4-8", {
        total_input_tokens: 85_000,
        used_percentage: 42,
      }),
    ).toBe(200_000);
    expect(
      contextWindowTokens("claude-opus-4-8", {
        total_input_tokens: 85_000,
        used_percentage: 8,
      }),
    ).toBe(1_000_000);
  });

  it("defaults to the standard 200k window when nothing is derivable", () => {
    expect(contextWindowTokens("claude-opus-4-8", null)).toBe(DEFAULT_WINDOW_TOKENS);
    expect(
      contextWindowTokens(null, { total_input_tokens: 0, used_percentage: 0 }),
    ).toBe(DEFAULT_WINDOW_TOKENS);
    expect(contextWindowTokens(null, { total_input_tokens: 85_000 })).toBe(
      DEFAULT_WINDOW_TOKENS,
    );
  });
});

describe("formatTokens", () => {
  it("floors sub-1M counts to thousands, matching statusline.py's int()", () => {
    expect(formatTokens(85_000)).toBe("85k");
    expect(formatTokens(85_999)).toBe("85k");
    expect(formatTokens(500_000)).toBe("500k");
  });

  it("renders 1M-and-up in millions", () => {
    expect(formatTokens(1_000_000)).toBe("1M");
    expect(formatTokens(1_500_000)).toBe("1.5M");
  });
});

describe("contextLabel", () => {
  it("reads used / window · percent, truncating the percentage", () => {
    expect(contextLabel(85_000, 8.9, 1_000_000)).toBe("85k / 1M · 8%");
  });

  it("anchors on the window even when tokens or percent are absent", () => {
    expect(contextLabel(null, 8, 1_000_000)).toBe("— / 1M · 8%");
    expect(contextLabel(85_000, null, 200_000)).toBe("85k / 200k");
  });
});

describe("contextFillPercent", () => {
  it("uses the reported percentage when present", () => {
    expect(contextFillPercent(85_000, 42, 1_000_000)).toBe(42);
  });

  it("derives from tokens over the window when no percentage is reported", () => {
    expect(contextFillPercent(100_000, null, 200_000)).toBe(50);
  });

  it("clamps and empties degenerate inputs", () => {
    expect(contextFillPercent(300, 150, 200_000)).toBe(100);
    expect(contextFillPercent(null, null, 200_000)).toBe(0);
  });
});

describe("contextTickPercents", () => {
  it("places the 120k / 180k boundaries as percentages of the window", () => {
    expect(contextTickPercents(1_000_000)).toEqual([
      { tokens: 120_000, percent: 12 },
      { tokens: 180_000, percent: 18 },
    ]);
  });

  it("drops a boundary that sits at or beyond the window edge", () => {
    expect(contextTickPercents(150_000).map((t) => t.tokens)).toEqual([120_000]);
    expect(contextTickPercents(120_000).map((t) => t.tokens)).toEqual([]);
  });
});

describe("contextReading", () => {
  it("is silent when there is no context object at all", () => {
    expect(contextReading("claude-opus-4-8", null)).toBeNull();
    expect(contextReading("claude-opus-4-8", undefined)).toBeNull();
  });

  it("is silent when the context carries neither a token count nor a percentage", () => {
    expect(
      contextReading("claude-opus-4-8", {
        total_input_tokens: null,
        used_percentage: null,
      }),
    ).toBeNull();
  });

  it("reads from a token count alone", () => {
    const reading = contextReading("claude-opus-4-8", { total_input_tokens: 100_000 });
    expect(reading?.usedTokens).toBe(100_000);
    expect(reading?.usedPercentage).toBeNull();
    expect(reading?.windowTokens).toBe(DEFAULT_WINDOW_TOKENS);
    expect(reading?.label).toBe("100k / 200k");
  });

  it("reads from a percentage alone", () => {
    const reading = contextReading("claude-opus-4-8", { used_percentage: 42 });
    expect(reading?.usedTokens).toBeNull();
    expect(reading?.usedPercentage).toBe(42);
    expect(reading?.label).toBe("— / 200k · 42%");
  });

  it("takes the window the Agent reported, before any turn has used a token", () => {
    const reading = contextReading("Gemini 4 Argon (Medium)", {
      total_input_tokens: 0,
      used_percentage: 0,
      window_tokens: 1_048_576,
    });
    expect(reading?.windowTokens).toBe(1_048_576);
    expect(reading?.label).toBe("0k / 1M · 0%");
  });

  it("prefers the reported window over one derived from the usage", () => {
    const reading = contextReading("Gemini 4 Argon (Medium)", {
      total_input_tokens: 13_732,
      used_percentage: 1.31,
      window_tokens: 400_000,
    });
    expect(reading?.windowTokens).toBe(400_000);
    expect(reading?.label).toBe("13k / 400k · 1%");
  });

  it("ignores a reported window that is not positive", () => {
    const reading = contextReading("claude-opus-4-8", {
      total_input_tokens: 100_000,
      window_tokens: 0,
    });
    expect(reading?.windowTokens).toBe(DEFAULT_WINDOW_TOKENS);
  });

  it("takes the window from the model id's own hint", () => {
    const reading = contextReading("claude-fable-5[1m]", {
      total_input_tokens: 85_000,
      used_percentage: 8.5,
    });
    expect(reading?.windowTokens).toBe(1_000_000);
    expect(reading?.label).toBe("85k / 1M · 8%");
  });
});
