import type { Terminal } from "ghostty-web";

const GHOSTTY_MIN_THUMB_HEIGHT_PX = 20;

export interface ScrollbarThumb {
  topPx: number;
  heightPx: number;
}

export function scrollbarThumb(
  viewportY: number,
  scrollbackLength: number,
  rows: number,
  trackHeightPx: number,
): ScrollbarThumb | null {
  if (scrollbackLength <= 0 || trackHeightPx <= 0) return null;
  const totalLines = scrollbackLength + rows;
  const heightPx = Math.min(
    trackHeightPx,
    Math.max(GHOSTTY_MIN_THUMB_HEIGHT_PX, (rows / totalLines) * trackHeightPx),
  );
  const fractionFromBottom = viewportY / scrollbackLength;
  const topPx = (trackHeightPx - heightPx) * (1 - fractionFromBottom);
  return { topPx, heightPx };
}

interface RendererWithScrollbar {
  renderScrollbar?: (
    viewportY: number,
    scrollbackLength: number,
    rows: number,
    opacity?: number,
  ) => void;
}

export function attachScrollbarOverlay(
  term: Terminal,
  track: HTMLElement,
  thumb: HTMLElement,
): () => void {
  const renderer = (term as unknown as { renderer?: RendererWithScrollbar }).renderer;
  if (!renderer || typeof renderer.renderScrollbar !== "function") {
    return () => {};
  }
  renderer.renderScrollbar = (viewportY, scrollbackLength, rows, opacity = 1) => {
    const geometry = scrollbarThumb(
      viewportY,
      scrollbackLength,
      rows,
      track.clientHeight,
    );
    if (!geometry) {
      track.style.opacity = "0";
      return;
    }
    track.style.opacity = String(opacity);
    thumb.style.top = `${geometry.topPx}px`;
    thumb.style.height = `${geometry.heightPx}px`;
  };
  return () => {
    delete (renderer as { renderScrollbar?: unknown }).renderScrollbar;
  };
}
