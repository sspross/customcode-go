import type { Terminal } from "ghostty-web";
import { type RefObject, useEffect } from "react";
import {
  FLING_MIN_VELOCITY_PX_PER_MS,
  FLING_VELOCITY_WINDOW_MS,
  flingStep,
  linesForDrag,
  type TouchSample,
  velocityFromSamples,
} from "@/hooks/touch-scroll";

const SCROLL_THRESHOLD_PX = 10;

const FLING_MAX_FRAME_AFTER_A_BACKGROUND_TAB_MS = 50;

const FLING_FRAMES_STUCK_AT_HISTORY_END = 2;

export function useTouchScroll(
  containerRef: RefObject<HTMLElement | null>,
  termRef: RefObject<Terminal | undefined>,
): void {
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    let startY = 0;
    let cellHeightPx = 0;
    let appliedLines = 0;
    let tracking = false;
    let engaged = false;
    let samples: TouchSample[] = [];
    let fling: number | undefined;

    const cancelFling = () => {
      if (fling !== undefined) {
        cancelAnimationFrame(fling);
        fling = undefined;
      }
    };

    const startFling = (velocityPxPerMs: number, flingCellHeightPx: number) => {
      cancelFling();
      let velocity = velocityPxPerMs;
      let virtualDyPx = 0;
      let flingAppliedLines = 0;
      let stuckFrames = 0;
      let lastFrameMs = performance.now();

      const frame = () => {
        const term = termRef.current;
        if (!term || Math.abs(velocity) < FLING_MIN_VELOCITY_PX_PER_MS) {
          fling = undefined;
          return;
        }
        const now = performance.now();
        const dtMs = Math.min(
          now - lastFrameMs,
          FLING_MAX_FRAME_AFTER_A_BACKGROUND_TAB_MS,
        );
        lastFrameMs = now;

        const step = flingStep(velocity, dtMs);
        velocity = step.velocityPxPerMs;
        virtualDyPx += step.distancePx;
        const target = linesForDrag(virtualDyPx, flingCellHeightPx);
        const delta = target - flingAppliedLines;
        if (delta !== 0) {
          const before = term.viewportY;
          term.scrollLines(delta);
          flingAppliedLines = target;
          stuckFrames = term.viewportY === before ? stuckFrames + 1 : 0;
          if (stuckFrames >= FLING_FRAMES_STUCK_AT_HISTORY_END) {
            fling = undefined;
            return;
          }
        }
        fling = requestAnimationFrame(frame);
      };
      fling = requestAnimationFrame(frame);
    };

    const onTouchStart = (event: TouchEvent) => {
      cancelFling();
      const term = termRef.current;
      if (event.touches.length !== 1 || !term) {
        tracking = false;
        return;
      }
      tracking = true;
      engaged = false;
      appliedLines = 0;
      startY = event.touches[0].clientY;
      samples = [{ tMs: performance.now(), y: startY }];
      cellHeightPx = term.rows > 0 ? el.clientHeight / term.rows : 0;
    };

    const onTouchMove = (event: TouchEvent) => {
      const term = termRef.current;
      if (!tracking || event.touches.length !== 1 || !term) return;
      const y = event.touches[0].clientY;
      const dy = y - startY;
      const nowMs = performance.now();
      samples.push({ tMs: nowMs, y });
      while (samples.length > 2 && nowMs - samples[0].tMs > FLING_VELOCITY_WINDOW_MS) {
        samples.shift();
      }
      if (!engaged) {
        if (Math.abs(dy) < SCROLL_THRESHOLD_PX) return;
        engaged = true;
      }
      event.preventDefault();
      const target = linesForDrag(dy, cellHeightPx);
      const delta = target - appliedLines;
      if (delta !== 0) {
        term.scrollLines(delta);
        appliedLines = target;
      }
    };

    const onTouchEnd = (event: TouchEvent) => {
      if (engaged) {
        event.preventDefault();
        event.stopPropagation();
        const velocity = velocityFromSamples(samples, FLING_VELOCITY_WINDOW_MS);
        if (Math.abs(velocity) >= FLING_MIN_VELOCITY_PX_PER_MS && cellHeightPx > 0) {
          startFling(velocity, cellHeightPx);
        }
      }
      tracking = false;
      engaged = false;
      samples = [];
    };

    const onTouchCancel = () => {
      cancelFling();
      tracking = false;
      engaged = false;
      samples = [];
    };

    const onWheel = () => cancelFling();

    el.addEventListener("touchstart", onTouchStart, { capture: true, passive: true });
    el.addEventListener("touchmove", onTouchMove, { capture: true, passive: false });
    el.addEventListener("touchend", onTouchEnd, { capture: true, passive: false });
    el.addEventListener("touchcancel", onTouchCancel, { capture: true });
    el.addEventListener("wheel", onWheel, { capture: true, passive: true });
    return () => {
      cancelFling();
      el.removeEventListener("touchstart", onTouchStart, { capture: true });
      el.removeEventListener("touchmove", onTouchMove, { capture: true });
      el.removeEventListener("touchend", onTouchEnd, { capture: true });
      el.removeEventListener("touchcancel", onTouchCancel, { capture: true });
      el.removeEventListener("wheel", onWheel, { capture: true });
    };
  }, [containerRef, termRef]);
}
