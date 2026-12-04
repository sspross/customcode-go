import type { PanelEdge } from "@/hooks/use-panel-width";
import { cn } from "@/lib/utils";

export interface PanelResizeHandleProps {
  edge: PanelEdge;
  dragging: boolean;
  onPointerDown: (event: React.PointerEvent<HTMLDivElement>) => void;
  onReset: () => void;
  testId?: string;
}

export function PanelResizeHandle({
  edge,
  dragging,
  onPointerDown,
  onReset,
  testId,
}: PanelResizeHandleProps) {
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: a pointer-only resize affordance; keyboard users keep the persisted/default width and can ignore it.
    <div
      data-testid={testId}
      onPointerDown={onPointerDown}
      onDoubleClick={onReset}
      title="Drag to resize · double-click to reset"
      className={cn(
        "panel-resize-handle group absolute inset-y-0 z-20 w-1.5 cursor-col-resize",
        edge === "end" ? "-right-[3px]" : "-left-[3px]",
      )}
    >
      <div
        className={cn(
          "pointer-events-none absolute inset-y-0 w-px transition-colors",
          edge === "end" ? "right-[3px]" : "left-[3px]",
          dragging ? "bg-primary-edge" : "bg-transparent group-hover:bg-edge",
        )}
      />
    </div>
  );
}
