import { useCallback, useEffect, useRef, useState } from "react";
import { readStoredChoice, writeStoredChoice } from "@/lib/stored-choice";

export type PanelEdge = "start" | "end";

export interface UsePanelWidthOptions {
  storageKey: string;
  defaultWidth: number;
  minWidth: number;
  maxWidth: number;
  edge: PanelEdge;
}

export interface PanelWidthControls {
  width: number;
  dragging: boolean;
  startDrag: (event: React.PointerEvent<HTMLDivElement>) => void;
  reset: () => void;
}

export function clampWidth(width: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, width));
}

export function panelStorageKey(storageKey: string): string {
  return `customcode.panel.${storageKey}`;
}

export interface DragGeometry {
  startWidth: number;
  startPointerX: number;
  pointerX: number;
  edge: PanelEdge;
  minWidth: number;
  maxWidth: number;
}

export function nextWidthFromDrag({
  startWidth,
  startPointerX,
  pointerX,
  edge,
  minWidth,
  maxWidth,
}: DragGeometry): number {
  const delta = pointerX - startPointerX;
  const raw = edge === "end" ? startWidth + delta : startWidth - delta;
  return clampWidth(raw, minWidth, maxWidth);
}

export function parseStoredWidth(
  raw: string | null,
  min: number,
  max: number,
): number | null {
  if (raw == null) return null;
  const value = Number.parseFloat(raw);
  if (!Number.isFinite(value)) return null;
  return clampWidth(value, min, max);
}

function loadStoredWidth(storageKey: string, min: number, max: number): number | null {
  return parseStoredWidth(readStoredChoice(panelStorageKey(storageKey)), min, max);
}

function saveStoredWidth(storageKey: string, width: number): void {
  writeStoredChoice(panelStorageKey(storageKey), String(Math.round(width)));
}

export function usePanelWidth({
  storageKey,
  defaultWidth,
  minWidth,
  maxWidth,
  edge,
}: UsePanelWidthOptions): PanelWidthControls {
  const [width, setWidth] = useState<number>(
    () =>
      loadStoredWidth(storageKey, minWidth, maxWidth) ??
      clampWidth(defaultWidth, minWidth, maxWidth),
  );
  const [dragging, setDragging] = useState(false);

  const widthRef = useRef(width);
  widthRef.current = width;

  useEffect(() => {
    saveStoredWidth(storageKey, width);
  }, [storageKey, width]);

  const startDrag = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      event.preventDefault();
      const handle = event.currentTarget;
      const startPointerX = event.clientX;
      const startWidth = widthRef.current;
      handle.setPointerCapture(event.pointerId);
      setDragging(true);

      const onMove = (moveEvent: PointerEvent) => {
        setWidth(
          nextWidthFromDrag({
            startWidth,
            startPointerX,
            pointerX: moveEvent.clientX,
            edge,
            minWidth,
            maxWidth,
          }),
        );
      };
      const onUp = (upEvent: PointerEvent) => {
        handle.releasePointerCapture(upEvent.pointerId);
        handle.removeEventListener("pointermove", onMove);
        handle.removeEventListener("pointerup", onUp);
        handle.removeEventListener("pointercancel", onUp);
        setDragging(false);
      };
      handle.addEventListener("pointermove", onMove);
      handle.addEventListener("pointerup", onUp);
      handle.addEventListener("pointercancel", onUp);
    },
    [edge, minWidth, maxWidth],
  );

  const reset = useCallback(
    () => setWidth(clampWidth(defaultWidth, minWidth, maxWidth)),
    [defaultWidth, minWidth, maxWidth],
  );

  return { width, dragging, startDrag, reset };
}
