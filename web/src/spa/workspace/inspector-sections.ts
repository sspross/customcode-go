import { useCallback, useState } from "react";
import { readStoredChoice, writeStoredChoice } from "@/lib/stored-choice";

const STORAGE_PREFIX = "customcode.inspector.section.";

export function sectionStorageKey(name: string): string {
  return `${STORAGE_PREFIX}${name}`;
}

export function parseCollapsed(raw: string | null, defaultCollapsed = false): boolean {
  if (raw === "1") return true;
  if (raw === "0") return false;
  return defaultCollapsed;
}

function loadCollapsed(name: string, defaultCollapsed: boolean): boolean {
  return parseCollapsed(readStoredChoice(sectionStorageKey(name)), defaultCollapsed);
}

function saveCollapsed(name: string, collapsed: boolean): void {
  writeStoredChoice(sectionStorageKey(name), collapsed ? "1" : "0");
}

export const NO_TELEMETRY_NOTE = "No Telemetry yet.";
export const NO_LIMITS_NOTE = "No limits reported.";

export interface SectionCollapse {
  collapsed: boolean;
  toggle: () => void;
  setCollapsed: (collapsed: boolean) => void;
}

export function useSectionCollapse(
  name: string,
  defaultCollapsed = false,
): SectionCollapse {
  const [collapsed, setCollapsedState] = useState<boolean>(() =>
    loadCollapsed(name, defaultCollapsed),
  );
  const toggle = useCallback(() => {
    setCollapsedState((prev) => {
      const next = !prev;
      saveCollapsed(name, next);
      return next;
    });
  }, [name]);
  const setCollapsed = useCallback(
    (next: boolean) => {
      saveCollapsed(name, next);
      setCollapsedState(next);
    },
    [name],
  );
  return { collapsed, toggle, setCollapsed };
}
