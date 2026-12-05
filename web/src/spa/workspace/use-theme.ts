import { useCallback } from "react";
import { useDocumentTheme } from "@/hooks/use-document-theme";
import { usePrefersDark } from "@/hooks/use-prefers-dark";
import { useStoredChoice } from "@/hooks/use-stored-choice";
import {
  nextMode,
  normalizeMode,
  type ResolvedTheme,
  resolveTheme,
  THEME_STORAGE_KEY,
  type ThemeMode,
} from "@/workspace/theme";

export interface ThemeControl {
  mode: ThemeMode;
  resolved: ResolvedTheme;
  cycle: () => void;
}

export function useTheme(): ThemeControl {
  const [mode, setMode] = useStoredChoice(THEME_STORAGE_KEY, normalizeMode);
  const prefersDark = usePrefersDark();

  const resolved = resolveTheme(mode, prefersDark);

  useDocumentTheme(resolved);

  const cycle = useCallback(() => setMode(nextMode), [setMode]);

  return { mode, resolved, cycle };
}
