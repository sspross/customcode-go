import { useCallback } from "react";
import type { SplitDir } from "@/workspace/layout";

const MIN_PANE_FRACTION = 0.05;

export interface DividerDragParams {
  path: number[];
  dividerIndex: number;
  dir: SplitDir;
  sizes: number[];
  total: number;
  origin: number;
}

export function useSplitDrag(
  onResize: (path: number[], sizes: number[]) => void,
  onCommit: () => void,
): (params: DividerDragParams, event: React.MouseEvent) => void {
  return useCallback(
    (params: DividerDragParams, event: React.MouseEvent) => {
      event.preventDefault();
      event.stopPropagation();
      const { path, dividerIndex, dir, sizes, total, origin } = params;
      if (total <= 0) return;

      const before = sizes.slice(0, dividerIndex).reduce((sum, size) => sum + size, 0);
      const pair = sizes[dividerIndex] + sizes[dividerIndex + 1];

      const onMove = (moveEvent: MouseEvent) => {
        const position = dir === "row" ? moveEvent.clientX : moveEvent.clientY;
        const cursorFraction = (position - origin) / total;
        const first = clamp(
          cursorFraction - before,
          MIN_PANE_FRACTION,
          pair - MIN_PANE_FRACTION,
        );
        const next = [...sizes];
        next[dividerIndex] = first;
        next[dividerIndex + 1] = pair - first;
        onResize(path, next);
      };

      const onUp = () => {
        window.removeEventListener("mousemove", onMove);
        window.removeEventListener("mouseup", onUp);
        onCommit();
      };

      window.addEventListener("mousemove", onMove);
      window.addEventListener("mouseup", onUp);
    },
    [onResize, onCommit],
  );
}

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value));
}
