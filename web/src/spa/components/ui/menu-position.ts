export const MENU_MIN_WIDTH_PX = 160;

export const MENU_EDGE_GAP_PX = 8;

export interface MenuSize {
  width: number;
  height: number;
}

export interface MenuPoint {
  left: number;
  top: number;
}

// Before the box is measured only the minimum width is known, so the horizontal
// clamp applies and the vertical one waits: a first frame nudged up by a guessed
// height would be a visible jump.
export function menuPosition(
  x: number,
  y: number,
  viewportWidthPx: number,
  viewportHeightPx: number,
  size: MenuSize | null,
): MenuPoint {
  const width = Math.max(size?.width ?? 0, MENU_MIN_WIDTH_PX);
  const maxLeft = viewportWidthPx - width - MENU_EDGE_GAP_PX;
  const left = Math.max(MENU_EDGE_GAP_PX, Math.min(x, maxLeft));
  if (size == null) return { left, top: y };
  const maxTop = viewportHeightPx - size.height - MENU_EDGE_GAP_PX;
  return { left, top: Math.max(MENU_EDGE_GAP_PX, Math.min(y, maxTop)) };
}
