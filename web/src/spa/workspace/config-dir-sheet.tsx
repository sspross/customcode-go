import type { ReactNode } from "react";
import { useWindowKeydown } from "@/hooks/use-window-keydown";
import { fileName } from "@/workspace/config-tree";

export function ConfigDirEditorSheet({
  path,
  onBack,
  children,
}: {
  path: string;
  onBack: () => void;
  children: ReactNode;
}) {
  useWindowKeydown(
    (event) => {
      if (event.key !== "Escape") return;
      const el = event.target as HTMLElement | null;
      if (
        el &&
        (el.tagName === "INPUT" ||
          el.tagName === "TEXTAREA" ||
          el.tagName === "SELECT" ||
          el.isContentEditable)
      )
        return;
      event.preventDefault();
      onBack();
    },
    { capture: true },
  );

  return (
    <div
      data-testid="config-dir-sheet"
      className="fixed inset-0 z-40 flex h-dvh flex-col bg-background"
      style={{
        paddingTop: "var(--shell-top)",
        paddingBottom: "var(--safe-area-bottom)",
      }}
    >
      <div className="flex flex-none items-center gap-2 border-b border-border bg-surface px-2 py-1.5">
        <button
          type="button"
          data-testid="config-dir-sheet-back"
          onClick={onBack}
          className="flex flex-none items-center gap-1 rounded-md border border-border bg-panel py-0.5 pr-2 pl-1.5 text-[10px] uppercase tracking-[.08em] text-bright outline-none hover:bg-hover focus-visible:ring-1 focus-visible:ring-primary-edge"
        >
          <span aria-hidden="true" className="text-[9px] leading-none text-faint">
            ◂
          </span>
          back
        </button>
        <span className="min-w-0 flex-1 truncate text-[11px] text-bright" title={path}>
          {fileName(path)}
        </span>
      </div>
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden">{children}</div>
    </div>
  );
}
