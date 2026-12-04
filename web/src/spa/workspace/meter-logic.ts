import type { components } from "@/api/schema";
import { modelWindowHintTokens } from "@/workspace/model-family";

type Context = components["schemas"]["ContextUsageIn"];

const CONTEXT_WARNING_TOKENS = 120_000;
const CONTEXT_ERROR_TOKENS = 180_000;

export const CONTEXT_GREEN = "var(--ok)";
export const CONTEXT_ORANGE = "var(--attention)";
export const CONTEXT_RED = "var(--danger)";

export function contextColor(usedTokens: number): string {
  if (usedTokens >= CONTEXT_ERROR_TOKENS) return CONTEXT_RED;
  if (usedTokens >= CONTEXT_WARNING_TOKENS) return CONTEXT_ORANGE;
  return CONTEXT_GREEN;
}

const WINDOW_WARNING_PERCENT = 70;
const WINDOW_DANGER_PERCENT = 90;

export const WINDOW_CALM = "var(--ok)";
export const WINDOW_ORANGE = "var(--attention)";
export const WINDOW_RED = "var(--danger)";

export function windowColor(usedPercentage: number): string {
  if (usedPercentage >= WINDOW_DANGER_PERCENT) return WINDOW_RED;
  if (usedPercentage >= WINDOW_WARNING_PERCENT) return WINDOW_ORANGE;
  return WINDOW_CALM;
}

export function clampPercent(value: number): number {
  if (Number.isNaN(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

export const DEFAULT_WINDOW_TOKENS = 200_000;

const KNOWN_WINDOW_TOKENS: readonly number[] = [200_000, 500_000, 1_000_000];

function nearestKnownWindow(rawTokens: number): number {
  return KNOWN_WINDOW_TOKENS.reduce((best, candidate) =>
    Math.abs(candidate - rawTokens) < Math.abs(best - rawTokens) ? candidate : best,
  );
}

export function contextWindowTokens(
  model: string | null | undefined,
  context: Context | null | undefined,
): number {
  const reported = context?.window_tokens;
  if (reported != null && reported > 0) return reported;

  const hint = modelWindowHintTokens(model);
  if (hint != null) return hint;

  const tokens = context?.total_input_tokens;
  const percent = context?.used_percentage;
  if (tokens != null && tokens > 0 && percent != null && percent > 0) {
    return nearestKnownWindow(tokens / (percent / 100));
  }
  return DEFAULT_WINDOW_TOKENS;
}

export function formatTokens(tokens: number): string {
  if (tokens >= 1_000_000) {
    return `${(tokens / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  }
  return `${Math.floor(tokens / 1000)}k`;
}

export function contextLabel(
  usedTokens: number | null | undefined,
  usedPercentage: number | null | undefined,
  windowTokens: number,
): string {
  const used = usedTokens == null ? "—" : formatTokens(usedTokens);
  const pct = usedPercentage == null ? "" : ` · ${Math.floor(usedPercentage)}%`;
  return `${used} / ${formatTokens(windowTokens)}${pct}`;
}

export function contextFillPercent(
  usedTokens: number | null | undefined,
  usedPercentage: number | null | undefined,
  windowTokens: number,
): number {
  if (usedPercentage != null) return clampPercent(usedPercentage);
  if (usedTokens != null && windowTokens > 0) {
    return clampPercent((usedTokens / windowTokens) * 100);
  }
  return 0;
}

export interface ContextReading {
  usedTokens: number | null;
  usedPercentage: number | null;
  windowTokens: number;
  label: string;
}

export function contextReading(
  model: string | null | undefined,
  context: Context | null | undefined,
): ContextReading | null {
  if (context == null) return null;
  const usedTokens = context.total_input_tokens ?? null;
  const usedPercentage = context.used_percentage ?? null;
  if (usedTokens == null && usedPercentage == null) return null;
  const windowTokens = contextWindowTokens(model, context);
  return {
    usedTokens,
    usedPercentage,
    windowTokens,
    label: contextLabel(usedTokens, usedPercentage, windowTokens),
  };
}

export function contextTickPercents(
  windowTokens: number,
): { tokens: number; percent: number }[] {
  if (windowTokens <= 0) return [];
  return [CONTEXT_WARNING_TOKENS, CONTEXT_ERROR_TOKENS]
    .map((tokens) => ({ tokens, percent: (tokens / windowTokens) * 100 }))
    .filter((tick) => tick.percent > 0 && tick.percent < 100);
}
