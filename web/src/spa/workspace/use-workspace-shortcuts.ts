import { useShortcuts } from "@/hooks/use-shortcuts";
import { matchShortcut, type ShortcutAction } from "@/workspace/shortcuts";

export interface ShortcutHandlers {
  split: (direction: "vertical" | "horizontal") => void;
  openEditor: () => void;
}

export function useWorkspaceShortcuts(handlers: ShortcutHandlers): void {
  useShortcuts(matchShortcut, (action: ShortcutAction) => {
    switch (action.kind) {
      case "split":
        handlers.split(action.direction);
        break;
      case "openEditor":
        handlers.openEditor();
        break;
    }
  });
}
