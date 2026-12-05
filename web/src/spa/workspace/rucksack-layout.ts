import { useMinWidth } from "@/hooks/use-min-width";
import { useStoredChoice } from "@/hooks/use-stored-choice";
import { RUCKSACK_WIDE_MIN_PX } from "@/workspace/breakpoints";
import type { ColumnKind } from "@/workspace/config-dir-nav";

export const RUCKSACK_SHARED_PANEL = {
  storageKey: "rucksack-shared",
  defaultWidth: 290,
  minWidth: 200,
  maxWidth: 420,
} as const;

export const RUCKSACK_HARNESS_PANEL = {
  storageKey: "rucksack-harness",
  defaultWidth: 230,
  minWidth: 180,
  maxWidth: 420,
} as const;

export const RUCKSACK_RESULT_PANEL = {
  storageKey: "rucksack-result",
  defaultWidth: 300,
  minWidth: 200,
  maxWidth: 420,
} as const;

export const RUCKSACK_TAB_STORAGE_KEY = "customcode.rucksack.zone";
const ENVIRONMENT_TAB_FORMER_NAME = "carry-on";

export type WorkbenchMode = "desktop" | "mobile";

export type RucksackTab = "config-dir" | "environment";

export function workbenchMode(viewportWidthPx: number): WorkbenchMode {
  return viewportWidthPx >= RUCKSACK_WIDE_MIN_PX ? "desktop" : "mobile";
}

export type ConfigDirColumnSet = readonly ColumnKind[];

export function configDirColumns(mode: WorkbenchMode): ConfigDirColumnSet {
  return mode === "desktop" ? ["shared", "harness", "result"] : ["shared"];
}

export function parseTab(raw: string | null): RucksackTab {
  return raw === "environment" || raw === ENVIRONMENT_TAB_FORMER_NAME
    ? "environment"
    : "config-dir";
}

export function tabValue(tab: RucksackTab): string {
  return tab;
}

export type EscapeAction = "clear-filter" | "leave-view";

export function escapeAction(filter: string): EscapeAction {
  return filter === "" ? "leave-view" : "clear-filter";
}

export function noMatchMessage(query: string): string {
  return `Nothing here matches “${query.trim()}”.`;
}

export interface TabChoice {
  tab: RucksackTab;
  setTab: (tab: RucksackTab) => void;
}

export function useRucksackTab(): TabChoice {
  const [tab, setTab] = useStoredChoice(RUCKSACK_TAB_STORAGE_KEY, parseTab, tabValue);
  return { tab, setTab };
}

export function useWorkbenchMode(): WorkbenchMode {
  const wide = useMinWidth(RUCKSACK_WIDE_MIN_PX);
  return workbenchMode(wide ? RUCKSACK_WIDE_MIN_PX : 0);
}
