import { describe, expect, it } from "vitest";
import {
  MODEL_FAMILY_COLOR,
  MODEL_FAMILY_LABEL,
  modelFamilyColor,
  modelWindowHintTokens,
  ONE_MILLION_TOKENS,
  parseModelFamily,
} from "./model-family";

describe("parseModelFamily", () => {
  it("reads each family from its technical id", () => {
    expect(parseModelFamily("claude-opus-4-8")).toBe("opus");
    expect(parseModelFamily("claude-fable-5")).toBe("fable");
    expect(parseModelFamily("claude-mythos-1")).toBe("mythos");
    expect(parseModelFamily("claude-sonnet-5")).toBe("sonnet");
    expect(parseModelFamily("claude-haiku-4-5-20251001")).toBe("haiku");
  });

  it("reads the family through the `[1m]` window suffix", () => {
    expect(parseModelFamily("claude-opus-4-8[1m]")).toBe("opus");
    expect(parseModelFamily("claude-sonnet-5[1m]")).toBe("sonnet");
  });

  it("reads the family from the friendly display name", () => {
    expect(parseModelFamily("Opus 4.8 (1M context)")).toBe("opus");
    expect(parseModelFamily("Fable 5")).toBe("fable");
    expect(parseModelFamily("Claude Haiku 4.5")).toBe("haiku");
  });

  it("reads the gpt family from its technical ids", () => {
    expect(parseModelFamily("gpt-4o")).toBe("gpt");
    expect(parseModelFamily("gpt-5.2")).toBe("gpt");
  });

  it("reads the gemini family from the name agy reports", () => {
    expect(parseModelFamily("Gemini 4 Argon (Medium)")).toBe("gemini");
    expect(modelFamilyColor("Gemini 4 Argon (Medium)")).toBe(MODEL_FAMILY_COLOR.gemini);
  });

  it("returns unknown for an unrecognised, empty, or absent string", () => {
    expect(parseModelFamily("mistral-large")).toBe("unknown");
    expect(parseModelFamily("")).toBe("unknown");
    expect(parseModelFamily(null)).toBe("unknown");
    expect(parseModelFamily(undefined)).toBe("unknown");
  });
});

describe("modelFamilyColor", () => {
  it("maps a reported model to its family accent", () => {
    expect(modelFamilyColor("claude-opus-4-8")).toBe(MODEL_FAMILY_COLOR.opus);
    expect(modelFamilyColor("claude-haiku-4-5")).toBe(MODEL_FAMILY_COLOR.haiku);
  });

  it("gives the gpt family its own accent, never unknown's", () => {
    expect(modelFamilyColor("gpt-4o")).toBe(MODEL_FAMILY_COLOR.gpt);
    expect(modelFamilyColor("gpt-4o")).not.toBe(MODEL_FAMILY_COLOR.unknown);
  });

  it("gives an unknown model the dim accent", () => {
    expect(modelFamilyColor("mistral-large")).toBe(MODEL_FAMILY_COLOR.unknown);
  });

  it("assigns every family a distinct accent colour", () => {
    const colors = Object.values(MODEL_FAMILY_COLOR);
    expect(new Set(colors).size).toBe(colors.length);
  });

  it("labels each family for the badge", () => {
    expect(MODEL_FAMILY_LABEL.opus).toBe("Opus");
    expect(MODEL_FAMILY_LABEL.fable).toBe("Fable");
    expect(MODEL_FAMILY_LABEL.haiku).toBe("Haiku");
    expect(MODEL_FAMILY_LABEL.gpt).toBe("GPT");
    expect(MODEL_FAMILY_LABEL.unknown).toBe("Unknown");
  });
});

describe("modelWindowHintTokens", () => {
  it("reads a 1M window from the `[1m]` id suffix", () => {
    expect(modelWindowHintTokens("claude-opus-4-8[1m]")).toBe(ONE_MILLION_TOKENS);
    expect(modelWindowHintTokens("CLAUDE-SONNET-5[1M]")).toBe(ONE_MILLION_TOKENS);
  });

  it("reads a 1M window from the friendly `(1M context)` name", () => {
    expect(modelWindowHintTokens("Opus 4.8 (1M context)")).toBe(ONE_MILLION_TOKENS);
  });

  it("returns null when the id carries no window hint", () => {
    expect(modelWindowHintTokens("claude-opus-4-8")).toBeNull();
    expect(modelWindowHintTokens("Sonnet 5")).toBeNull();
    expect(modelWindowHintTokens(null)).toBeNull();
  });
});
