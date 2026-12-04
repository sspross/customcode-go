import type { ResolvedTheme } from "@/hooks/use-resolved-theme";

export type { ResolvedTheme };

export type ThemeMode = "system" | "light" | "dark";

export const THEME_STORAGE_KEY = "customcode.theme";

export const THEME_MODES: readonly ThemeMode[] = ["system", "light", "dark"];

export function isThemeMode(value: unknown): value is ThemeMode {
  return value === "system" || value === "light" || value === "dark";
}

export function normalizeMode(raw: string | null | undefined): ThemeMode {
  return isThemeMode(raw) ? raw : "system";
}

export function nextMode(current: ThemeMode): ThemeMode {
  const index = THEME_MODES.indexOf(current);
  return THEME_MODES[(index + 1) % THEME_MODES.length];
}

export function resolveTheme(
  mode: ThemeMode,
  systemPrefersDark: boolean,
): ResolvedTheme {
  if (mode === "system") return systemPrefersDark ? "dark" : "light";
  return mode;
}

export function modeLabel(mode: ThemeMode): string {
  return mode === "system" ? "System" : mode === "light" ? "Light" : "Dark";
}

export function modeGlyph(mode: ThemeMode): string {
  return mode === "system" ? "◐" : mode === "light" ? "☀" : "☾";
}
