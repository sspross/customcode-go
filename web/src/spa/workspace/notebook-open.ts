import { useCallback } from "react";
import { panelStorageKey } from "@/hooks/use-panel-width";
import { useStoredChoice } from "@/hooks/use-stored-choice";

export function notebookOpenStorageKey(): string {
  return `${panelStorageKey("notebook")}.open`;
}

export function parseNotebookOpen(raw: string | null): boolean {
  return raw === "1";
}

function serializeNotebookOpen(open: boolean): string {
  return open ? "1" : "0";
}

export interface NotebookOpen {
  open: boolean;
  toggle: () => void;
  close: () => void;
}

export function useNotebookOpen(): NotebookOpen {
  const [open, setOpen] = useStoredChoice(
    notebookOpenStorageKey(),
    parseNotebookOpen,
    serializeNotebookOpen,
  );

  const toggle = useCallback(() => setOpen((prev) => !prev), [setOpen]);
  const close = useCallback(() => setOpen(false), [setOpen]);

  return { open, toggle, close };
}
