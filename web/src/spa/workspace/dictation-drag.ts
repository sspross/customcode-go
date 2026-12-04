export interface DragOffset {
  x: number;
  y: number;
}

export function draggedOffset(start: DragOffset, delta: DragOffset): DragOffset {
  return {
    x: Math.round(start.x + delta.x),
    y: Math.max(0, Math.round(start.y + delta.y)),
  };
}
