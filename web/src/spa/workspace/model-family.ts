export type ModelFamily =
  | "fable"
  | "mythos"
  | "opus"
  | "sonnet"
  | "haiku"
  | "gpt"
  | "gemini"
  | "unknown";

export const ONE_MILLION_TOKENS = 1_000_000;

export const MODEL_FAMILY_COLOR: Record<ModelFamily, string> = {
  fable: "var(--family-fable)",
  mythos: "var(--family-mythos)",
  opus: "var(--family-opus)",
  sonnet: "var(--family-sonnet)",
  haiku: "var(--family-haiku)",
  gpt: "var(--family-gpt)",
  gemini: "var(--family-gemini)",
  unknown: "var(--family-unknown)",
};

export const MODEL_FAMILY_LABEL: Record<ModelFamily, string> = {
  fable: "Fable",
  mythos: "Mythos",
  opus: "Opus",
  sonnet: "Sonnet",
  haiku: "Haiku",
  gpt: "GPT",
  gemini: "Gemini",
  unknown: "Unknown",
};

const FAMILY_KEYWORDS: readonly Exclude<ModelFamily, "unknown">[] = [
  "fable",
  "mythos",
  "opus",
  "sonnet",
  "haiku",
  "gpt",
  "gemini",
];

export function parseModelFamily(model: string | null | undefined): ModelFamily {
  if (!model) return "unknown";
  const text = model.toLowerCase();
  for (const family of FAMILY_KEYWORDS) {
    if (text.includes(family)) return family;
  }
  return "unknown";
}

export function modelFamilyColor(model: string | null | undefined): string {
  return MODEL_FAMILY_COLOR[parseModelFamily(model)];
}

export function modelWindowHintTokens(model: string | null | undefined): number | null {
  if (!model) return null;
  const text = model.toLowerCase();
  if (text.includes("[1m]") || text.includes("1m context")) return ONE_MILLION_TOKENS;
  return null;
}
