import { useStoredChoice } from "@/hooks/use-stored-choice";
import {
  normalizeSidebarView,
  SIDEBAR_VIEW_STORAGE_KEY,
  type SidebarView,
} from "@/workspace/sidebar-view";

export interface SidebarViewControl {
  view: SidebarView;
  setView: (next: SidebarView) => void;
}

export function useSidebarView(): SidebarViewControl {
  const [view, setView] = useStoredChoice(
    SIDEBAR_VIEW_STORAGE_KEY,
    normalizeSidebarView,
  );
  return { view, setView };
}
